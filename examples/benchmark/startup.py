"""Compare fresh CLI processes against a loopback Kubernetes API. Requires POSIX."""

import argparse
import json
import os
import pty
import select
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from statistics import median
from urllib.parse import parse_qs, urlsplit


def discovery():
    groups, schemas = [], {}
    routes = {
        "/api": {"kind": "APIVersions", "versions": ["v1"]},
        "/apis": {"kind": "APIGroupList", "groups": groups},
        "/openapi/v3": {"paths": schemas},
    }
    for i in range(25):
        root, version, kinds = "/api/v1", "v1", ["Pod", "Service"]
        if i:
            group = f"group{i}.example.org"
            version = group + "/v1"
            preferred = {"groupVersion": version, "version": "v1"}
            groups.append({"name": group, "versions": [preferred], "preferredVersion": preferred})
            root, kinds = "/apis/" + version, [f"Widget{i}"]
        routes[root] = {
            "kind": "APIResourceList", "groupVersion": version,
            "resources": [{"name": kind.lower() + "s", "singularName": kind.lower(),
                           "kind": kind, "namespaced": True, "verbs": ["get", "list"]} for kind in kinds],
        }
        schemas[root[1:]] = {"serverRelativeURL": "/openapi/v3" + root}
        routes["/openapi/v3" + root] = b"\x0a\x053.0.0"  # Document{openapi: "3.0.0"} in protobuf
    return routes


def resource(kind, name):
    obj = {"apiVersion": "v1", "kind": kind, "metadata": {"name": name, "namespace": "default"}}
    if kind == "Service":
        obj["spec"] = {"selector": {"app": "web"}}
    else:
        obj["metadata"]["labels"] = {"app": name}
    return obj


class API(BaseHTTPRequestHandler):
    routes = discovery()

    def do_GET(self):
        url = urlsplit(self.path)
        self.server.requests.append(url.path)
        time.sleep(0.005)
        body = self.routes.get(url.path)
        if url.path in ("/api/v1/namespaces/default/pods", "/api/v1/namespaces/default/services"):
            kind = "Pod" if url.path.endswith("/pods") else "Service"
            names = ["web", "other"] if kind == "Pod" else ["frontend"]
            if parse_qs(url.query).get("fieldSelector") == ["metadata.name=web"]:
                names = ["web"]
            body = {"kind": kind + "List", "apiVersion": "v1", "items": [resource(kind, n) for n in names]}
        if body is None:
            self.send_error(404)
            return
        content_type = "application/com.github.proto-openapi.spec.v3@v1.0+protobuf"
        if not isinstance(body, bytes):
            content_type, body = "application/json", json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


def sample(start, requests):
    elapsed = time.perf_counter() - start
    paths = requests.copy()
    return elapsed * 1000, sum(path.startswith("/openapi/") for path in paths), len(paths)


def first_prompt(cmd, env, requests):
    master, slave = pty.openpty()
    try:
        start = time.perf_counter()
        proc = subprocess.Popen(cmd + ["shell"], env=env, stdin=slave, stdout=slave, stderr=slave)
        try:
            output = b""
            while "(fake) default »".encode() not in output:
                if not select.select([master], [], [], max(0, 10 - (time.perf_counter() - start)))[0]:
                    raise RuntimeError(f"No shell prompt: {output!r}")
                output += os.read(master, 4096)
            result = sample(start, requests)
            os.write(master, b"exit\r")
            if proc.wait(timeout=5):
                raise RuntimeError(f"Shell exited with {proc.returncode}")
            return result
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait()
    finally:
        os.close(master)
        os.close(slave)


def measure(api, binary, query, expected):
    with tempfile.TemporaryDirectory() as home:
        config = Path(home, "config")
        config.write_text(f"""apiVersion: v1
kind: Config
current-context: fake
contexts:
- name: fake
  context: {{cluster: fake, namespace: default}}
clusters:
- name: fake
  cluster: {{server: 'http://127.0.0.1:{api.server_port}'}}
""")
        env = {"HOME": home, "KUBECONFIG": str(config), "TERM": "xterm"}
        cmd = [str(binary.resolve(strict=True)), "--context", "fake", "--no-color"]
        api.requests = []
        if query is None:
            return first_prompt(cmd, env, api.requests)
        start = time.perf_counter()
        data = subprocess.check_output(cmd + ["query", query], env=env, timeout=10)
        result = sample(start, api.requests)
        if json.loads(data) != expected:
            raise RuntimeError(f"Unexpected result for {query}: {data!r}")
        return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    args = parser.parse_args()
    pod = {"p": [{"name": "web"}]}
    cases = [
        ("Pod", 'MATCH (p:Pod {name: "web"}) RETURN p.metadata.name AS name', pod),
        ("Service->Pod", "MATCH (s:Service)->(p:Pod) RETURN s.metadata.name AS name, p.metadata.name AS name",
         {**pod, "s": [{"name": "frontend"}]}),
        ("Shell prompt", None, None),
    ]
    # Allow client-go to request all discovery groups concurrently.
    ThreadingHTTPServer.request_queue_size = 128
    with ThreadingHTTPServer(("127.0.0.1", 0), API) as api:
        threading.Thread(target=api.serve_forever, daemon=True).start()
        print("Medians of 5 fresh processes, 25 API versions, 5 ms delay per request")
        print("Binary  Case             ms   OpenAPI   Total requests")
        for case, query, expected in cases:
            samples = {key: [] for key in vars(args)}
            for _ in range(5):
                for label, binary in vars(args).items():
                    samples[label].append(measure(api, binary, query, expected))
            for label, runs in samples.items():
                ms, schemas, total = map(median, zip(*runs))
                print(f"{label:<7} {case:<12} {ms:6.1f} {schemas:9} {total:8}", flush=True)
        api.shutdown()


if __name__ == "__main__":
    main()
