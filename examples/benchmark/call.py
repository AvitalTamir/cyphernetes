"""Measure reads against the shop fixture. For neighbors.jsonl run kube.py DIR/config 1000 86, then call.py DIR replay 1000."""

import json
import os
import subprocess
import sys
import time
from pathlib import Path

import tiktoken


def mcp(directory, tool, value):
    sample = Path(__file__).resolve().parents[2] / "docs/static/playground/shop.yaml"
    cmd = [directory / "cyphernetes", "mcp", "-n", "shop"]
    if (directory / "answers.json").exists():
        cmd.extend(["--context", "replay"])
    else:
        cmd.extend(["-f", sample])
    with subprocess.Popen(
        cmd, env=dict(os.environ, KUBECONFIG=str(directory / "config")),
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
    ) as proc:
        def send(method, params, request_id=None):
            msg = {"jsonrpc": "2.0", "method": method, "params": params}
            if request_id is not None:
                msg["id"] = request_id
            print(json.dumps(msg), file=proc.stdin, flush=True)
            if request_id is not None:
                for line in proc.stdout:
                    reply = json.loads(line)
                    if reply.get("id") == request_id:
                        break
                else:
                    raise ValueError("MCP closed before replying")
                if "error" in reply:
                    raise ValueError(reply["error"])
                return reply["result"]

        send("initialize", {
            "protocolVersion": "2025-06-18", "capabilities": {},
            "clientInfo": {"name": "shop", "version": "1"},
        }, 1)
        send("notifications/initialized", {})
        key = {"describe": "kind", "query_batch": "queries"}.get(tool, "query")
        result = send("tools/call", {"name": tool, "arguments": {key: value}}, 2)
        return result["content"][0]["text"]


def call(directory, tool, original):
    args = original
    jq = None
    if args[-2:-1] == ["--jq"]:
        args, jq = args[:-2], args[-1]
    log = directory / "requests.log"
    offset = log.stat().st_size if log.exists() else 0
    start = time.perf_counter()
    if tool == "kubectl":
        proc = subprocess.run(
            ["kubectl", "--kubeconfig", directory / "config", "--cache-dir", directory / "cache",
             "-n", "shop", "get", *args],
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
        )
        output = proc.stdout
        if proc.returncode:
            jq = None
    else:
        output = mcp(directory, tool, args if tool == "query_batch" else args[0])
    if jq is not None:
        output = subprocess.run(["jq", "-c", jq], input=output, stdout=subprocess.PIPE,
                                stderr=subprocess.STDOUT, text=True).stdout
    elapsed = round(1000 * (time.perf_counter() - start), 1)
    tokenize = tiktoken.get_encoding("o200k_base").encode_ordinary
    measurement = {"tool": tool, "args": original, "ms": elapsed,
                   "input": len(tokenize(" ".join([tool, *original]))), "tokens": len(tokenize(output))}
    if log.exists():
        paths = log.read_bytes()[offset:].splitlines()
        measurement["reads"] = sum(b"/namespaces/shop/" in path for path in paths)
        measurement["discovery"] = len(paths) - measurement["reads"]
    return measurement, output


if __name__ == "__main__":
    directory = Path(sys.argv[1])
    tool, *args = sys.argv[2:]
    if tool in ("replay", "replay-batch"):
        if len(args) != 1 or args[0] not in ("30", "120", "300", "1000") or not (directory / "answers.json").exists():
            sys.exit("replay needs a generated fixture and a size of 30, 120, 300 or 1000")
        source = "neighbors.jsonl" if args[0] == "1000" else "scaled.jsonl"
        runs = [json.loads(line) for line in Path(__file__).with_name(source).read_text().splitlines()]
        runs = [run for run in runs if run["size"] == int(args[0])]
        if tool == "replay-batch":
            if args[0] == "1000":
                sys.exit("the 1000-store trial already uses query_batch")
            queries = [run["args"] for run in runs if run["tool"] == "query"]
            # The first four reads are independent. Later calls depend on the answers.
            runs = [{"tool": "query_batch", "args": [q[0] for q in queries[:4]]}]
            runs.extend({"tool": "query", "args": q} for q in queries[4:])
        for run in runs:
            measured, output = call(directory, run["tool"], run["args"])
            print(json.dumps({**measured, "output": output}))
    else:
        measured, output = call(directory, tool, args)
        print(output)
        with (directory / "calls.jsonl").open("a") as log:
            print(json.dumps(measured), file=log)
