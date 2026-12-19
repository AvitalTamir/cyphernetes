"""Replay the sample shop or generate a larger, seeded shop for read-only trials."""

import json
import random
import re
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlsplit

import yaml


def stores(size, seed):
    if size < 4:
        raise ValueError("need at least four stores")
    rng = random.Random(seed)
    # Independent names and shuffled lists force joins on the actual fields.
    ids = iter(rng.sample(range(100000, 999999), 11 * size))
    objects, answers = [], {}

    def add(api, kind, name, labels=None, **fields):
        meta = {"name": name, "namespace": "shop"}
        if labels:
            meta["labels"] = labels
        objects.append({"apiVersion": api, "kind": kind, "metadata": meta, **fields})

    for i in range(size):
        app = f"app-{next(ids)}"
        ingress = f"route-{next(ids)}"
        service = "front-door" if i == 3 else f"svc-{next(ids)}"
        host = f"shop-{next(ids)}.example.com"
        path = f"/store/{next(ids)}"
        backend = {"service": {"name": service, "port": {"number": 80}}}
        rule = {"path": path, "pathType": "Prefix", "backend": backend}
        add("networking.k8s.io/v1", "Ingress", ingress,
            spec={"rules": [{"host": host, "http": {"paths": [rule]}}]})

        selector = {"app": app, "track": "stable"}
        if i == 0:
            del selector["track"]
        elif i == 1:
            selector["app"] = app.replace("app-", "ap-")
        add("v1", "Service", service, {"app": app},
            spec={"selector": selector, "ports": [{"port": 80}]})

        for track in ("stable", "preview"):
            deployment = f"workload-{next(ids)}"
            pod = f"pod-{next(ids)}"
            config = "shared-settings" if i == 2 and track == "stable" else f"settings-{next(ids)}"
            labels = {"app": app, "track": track}
            volume = {"name": "settings", "configMap": {"name": config}}
            container = {"name": "web", "image": "nginx:alpine",
                         "volumeMounts": [{"name": "settings", "mountPath": "/etc/settings"}]}
            spec = {"containers": [container], "volumes": [volume]}
            template = {"metadata": {"labels": labels}, "spec": spec}
            add("v1", "ConfigMap", config, data={"mode": track})
            add("apps/v1", "Deployment", deployment, labels,
                spec={"selector": {"matchLabels": labels}, "template": template})
            add("v1", "Pod", pod, labels, spec=spec, status={"phase": "Running"})

            if i < 4 and track == ("preview" if i == 0 else "stable"):
                answers[("preview", "missing", "settings", "control")[i]] = {
                    "ingress": ingress, "host": host, "path": path, "service": service,
                    "selector": selector, "deployment": deployment, "pod": pod, "labels": labels,
                }
    rng.shuffle(objects)
    return objects, answers


def endpoints(objects):
    groups, schemas = [], {}
    routes = {
        "/api": {"kind": "APIVersions", "versions": ["v1"]},
        "/apis": {"kind": "APIGroupList", "groups": groups},
        "/openapi/v3": {"paths": schemas},
    }
    aliases = {"Ingress": "ing", "Service": "svc", "Deployment": "deploy", "ConfigMap": "cm", "Pod": "po"}
    for version in sorted({obj["apiVersion"] for obj in objects}):
        root = "/api/v1"
        if "/" in version:
            group, ver = version.split("/")
            preferred = {"groupVersion": version, "version": ver}
            groups.append({"name": group, "versions": [preferred], "preferredVersion": preferred})
            root = "/apis/" + version

        schemas[root[1:]] = {"serverRelativeURL": "/openapi/v3" + root}
        routes["/openapi/v3" + root] = b"\x0a\x053.0.0"  # Empty OpenAPI 3.0.0 protobuf document
        resources = []
        routes[root] = {"kind": "APIResourceList", "groupVersion": version, "resources": resources}
        items = [obj for obj in objects if obj["apiVersion"] == version]
        for kind in sorted({obj["kind"] for obj in items}):
            name = "ingresses" if kind == "Ingress" else kind.lower() + "s"
            resources.append({"name": name, "kind": kind, "namespaced": True, "verbs": ["get", "list"],
                              "singularName": kind.lower(), "shortNames": [aliases[kind]]})
            listing = {"apiVersion": version, "kind": kind + "List", "items": []}
            routes[f"{root}/{name}"] = routes[f"{root}/namespaces/shop/{name}"] = listing
            for obj in items:
                if obj["kind"] == kind:
                    listing["items"].append(obj)
                    routes[f"{root}/namespaces/shop/{name}/{obj['metadata']['name']}"] = obj
    return routes


def select(items, query):
    for param in ("fieldSelector", "labelSelector"):
        for value in query.get(param, []):
            subset = re.fullmatch(r"([^ ,]+) in \(([^)]+)\)", value)
            if param == "labelSelector" and subset:
                key, labels = subset.groups()
                choices = {s.strip() for s in labels.split(",")}
                items = [x for x in items if x["metadata"].get("labels", {}).get(key) in choices]
                continue
            for predicate in value.split(","):
                key, sep, expected = predicate.replace("==", "=").partition("=")
                if not sep or key.endswith("!") or param == "fieldSelector" and key != "metadata.name":
                    raise ValueError("expected label equality, a label set or metadata.name")
                if param == "fieldSelector":
                    items = [x for x in items if x["metadata"]["name"] == expected]
                else:
                    items = [x for x in items if x["metadata"].get("labels", {}).get(key) == expected]
    return items


class Replay(BaseHTTPRequestHandler):
    def do_GET(self):
        url = urlsplit(self.path)
        with self.server.request_log.open("a") as log:
            print(url.path, file=log)
        reply = self.server.routes.get(url.path)
        if reply is None:
            self.send_error(404)
            return
        if isinstance(reply, dict) and "items" in reply:
            try:
                reply = dict(reply, items=select(reply["items"], parse_qs(url.query)))
            except ValueError as err:
                self.send_error(400, str(err))
                return
        content_type = "application/octet-stream"
        if not isinstance(reply, bytes):
            content_type, reply = "application/json", json.dumps(reply).encode()
        self.send_response(200)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(reply)))
        self.end_headers()
        self.wfile.write(reply)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    if len(sys.argv) not in (2, 4):
        sys.exit("usage: kube.py CONFIG [SIZE SEED]")
    target = Path(sys.argv[1])
    if len(sys.argv) == 4:
        objects, answers = stores(int(sys.argv[2]), int(sys.argv[3]))
        with target.with_name("answers.json").open("x") as out:
            print(json.dumps(answers, indent=2), file=out)
    else:
        sample = Path(__file__).resolve().parents[2] / "docs/static/playground/shop.yaml"
        objects = list(yaml.safe_load_all(sample.read_text()))
    with ThreadingHTTPServer(("127.0.0.1", 0), Replay) as server:
        server.routes = endpoints(objects)
        server.request_log = target.with_name("requests.log")
        with target.open("x") as config:
            config.write(f"""apiVersion: v1
kind: Config
current-context: replay
contexts:
- name: replay
  context: {{cluster: replay, namespace: shop}}
clusters:
- name: replay
  cluster: {{server: 'http://127.0.0.1:{server.server_port}'}}
""")
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
