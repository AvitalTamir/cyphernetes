"""Replay the playground manifests for read-only kubectl benchmarks."""

import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

import yaml


def endpoints():
    sample = Path(__file__).resolve().parents[2] / "docs/static/playground/shop.yaml"
    objects = list(yaml.safe_load_all(sample.read_text()))
    groups = []
    routes = {
        "/api": {"kind": "APIVersions", "versions": ["v1"]},
        "/apis": {"kind": "APIGroupList", "groups": groups},
    }
    for version in sorted({obj["apiVersion"] for obj in objects}):
        root = "/api/v1"
        if "/" in version:
            group, ver = version.split("/")
            preferred = {"groupVersion": version, "version": ver}
            groups.append({"name": group, "versions": [preferred], "preferredVersion": preferred})
            root = "/apis/" + version

        resources = []
        routes[root] = {"kind": "APIResourceList", "groupVersion": version, "resources": resources}
        items = [obj for obj in objects if obj["apiVersion"] == version]
        for kind in sorted({obj["kind"] for obj in items}):
            name = "ingresses" if kind == "Ingress" else kind.lower() + "s"
            resources.append({"name": name, "kind": kind, "namespaced": True, "verbs": ["get", "list"]})
            listing = {"apiVersion": version, "kind": kind + "List", "items": []}
            routes[f"{root}/{name}"] = routes[f"{root}/namespaces/shop/{name}"] = listing
            for obj in items:
                if obj["kind"] == kind:
                    listing["items"].append(obj)
                    routes[f"{root}/namespaces/shop/{name}/{obj['metadata']['name']}"] = obj
    return {path: json.dumps(value).encode() for path, value in routes.items()}


class Replay(BaseHTTPRequestHandler):
    routes = endpoints()

    def do_GET(self):
        body = self.routes.get(urlsplit(self.path).path)
        if body is None:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    with ThreadingHTTPServer(("127.0.0.1", 0), Replay) as server:
        with open(sys.argv[1], "x") as config:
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
