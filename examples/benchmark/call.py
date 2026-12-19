"""Measure a single read using the shop fixture. See docs/docs/mcp.md."""

import json
import subprocess
import sys
import time
from pathlib import Path

import tiktoken


def mcp(binary, tool, value):
    sample = Path(__file__).resolve().parents[2] / "docs/static/playground/shop.yaml"
    with subprocess.Popen(
        [binary, "mcp", "-n", "shop", "-f", sample],
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
    ) as proc:
        def send(method, params, request_id=None):
            msg = {"jsonrpc": "2.0", "method": method, "params": params}
            if request_id is not None:
                msg["id"] = request_id
            print(json.dumps(msg), file=proc.stdin, flush=True)
            if request_id is not None:
                reply = json.loads(proc.stdout.readline())
                if "error" in reply:
                    raise ValueError(reply["error"])
                return reply["result"]

        send("initialize", {
            "protocolVersion": "2025-06-18", "capabilities": {},
            "clientInfo": {"name": "shop", "version": "1"},
        }, 1)
        send("notifications/initialized", {})
        key = "kind" if tool == "describe" else "query"
        result = send("tools/call", {"name": tool, "arguments": {key: value}}, 2)
        return result["content"][0]["text"]


if __name__ == "__main__":
    directory = Path(sys.argv[1])
    tool, *args = sys.argv[2:]
    start = time.perf_counter()
    if tool == "kubectl":
        output = subprocess.run(
            ["kubectl", "--kubeconfig", directory / "config", "--cache-dir", directory / "cache",
             "-n", "shop", "get", *args],
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
        ).stdout
    else:
        output = mcp(directory / "cyphernetes", tool, *args)
    elapsed = round(1000 * (time.perf_counter() - start), 1)
    print(output)
    measurement = {"tool": tool, "args": args, "ms": elapsed,
                   "tokens": len(tiktoken.get_encoding("o200k_base").encode_ordinary(output))}
    with (directory / "calls.jsonl").open("a") as log:
        print(json.dumps(measurement), file=log)
