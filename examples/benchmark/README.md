# Agent trials

[Results and interpretation](../../docs/docs/mcp.md#agent-comparison) · [Recorded calls](scaled.jsonl) · [First ten-object trial](trial.jsonl)

## Reproduce a fixture

From the repository root, use Go 1.24+, Python 3 with uv, kubectl and jq. The recorded run used kubectl 1.32.3, jq 1.7.1 and tiktoken 0.14.0.

```bash
trial=$(mktemp -d)
go build -o "$trial/cyphernetes" ./cmd/cyphernetes
uv run --with pyyaml python examples/benchmark/kube.py "$trial/config" 30 42 &
replay=$!
```

Wait for `$trial/config`. The server listens on a random loopback port. Each store contributes one Ingress, one Service, two Deployments, two Pods and two ConfigMaps in `shop`. Names are independent and lists shuffled. The replay supports GET, lists, exact label selectors, a single label set with `in` and `metadata.name` equality. It serves minimal OpenAPI documents for three API versions, so kindless queries use built-in relationships. Every GET path goes to `requests.log` beside the config. The fixture has no authentication, admission, controllers or live traffic.

| Stores | Seed | Objects |
| ---: | ---: | ---: |
| 30 | 42 | 240 |
| 120 | 54 | 960 |
| 300 | 68 | 2,400 |

Run the recorded calls for the same size. Use a fresh directory for each fixture.

```bash
uv run --with tiktoken python examples/benchmark/call.py "$trial" replay 30
cat "$trial/answers.json"
kill "$replay"
```

The output includes the response text for checking the answers. To collect new calls, replace `replay 30` with a tool and arguments while the server is running. The wrapper appends measurements to `$trial/calls.jsonl`.

```bash
uv run --with tiktoken python examples/benchmark/call.py "$trial" kubectl services front-door -o json --jq '.spec.selector'
uv run --with tiktoken python examples/benchmark/call.py "$trial" query 'MATCH (s:Service {name:"front-door"}) RETURN s.spec.selector'
```

## Task given to each pair

Use fresh sessions of the same model, one per tool per size. Each agent has access to the wrapper alone. Keep the generator, answer key, other agent and transcripts out of its context. Ask for evidence in at most nine calls while minimizing tool input and returned text. Both agents can append `--jq 'EXPRESSION'` to filter output with `jq -c`.

> The synthetic shop namespace has shuffled names. Pods and Deployments have app and track (stable/preview) labels.
>
> 1. Get the exact selector of Service front-door.
> 2. Which Ingress name, host/path and Service reach a preview Deployment? Give the Deployment name, selector evidence and exact stable-only fix.
> 3. Which Ingress and Service select zero Pods? Show the current selector and corrected one, using Service metadata.labels.app as the intended app.
> 4. Which Deployment mounts the ConfigMap shared-settings and what Service and Ingress reach that Deployment?

The kubectl agent was told the wrapper supplies `kubectl -n shop get`, accepts comma-separated kinds and supports `-o json`. The MCP agent got the tool names, an Ingress → Service → Deployment example filtered by replicas, the syntax for a name selector and `WHERE NOT (s)->(:Pod)`. Both used the same generated kubeconfig. Each tool was warmed up once before scoring.

Score each answer against `answers.json` and the returned evidence. Require the requested names, values and fixes, one point per question. The 960- and 2,400-object MCP agents identified the Deployment through its ConfigMap volume. They did not separately verify the container mount path.

### Answers returned

Both agents in each pair agreed on the following fields. In each case `front-door` also selected `track=stable`. Both proposed adding `track=stable` to the preview Service and keeping it when correcting the empty Service’s app selector.

| Stores | Control app | Preview Ingress, route, Service, app and Deployment | Empty Ingress backend and app fix | Ingress → Service → settings consumer |
| ---: | --- | --- | --- | --- |
| 30 | app-571029 | route-216739, shop-877572.example.com/store/388389, svc-126225, app-770487, workload-872246 | route-671858 → svc-191161, ap-876646 → app-876646 | route-127824 → svc-688508 → workload-781453 |
| 120 | app-776911 | route-560259, shop-412397.example.com/store/606485, svc-683081, app-244156, workload-568189 | route-500657 → svc-318941, ap-866817 → app-866817 | route-668450 → svc-456628 → workload-534964 |
| 300 | app-158170 | route-589020, shop-883709.example.com/store/965335, svc-823094, app-877696, workload-707936 | route-378389 → svc-855005, ap-592025 → app-592025 | route-917300 → svc-919722 → workload-672247 |

## Measurement

`input` counts the tool name and arguments joined by single spaces. `tokens` counts returned text after any jq filter. Both use `o200k_base`. `ms` includes local process startup per call, including a new stdio server for every MCP call. Timings vary with machine load and exclude model time. A wrapper call can issue several Kubernetes API requests.

The pilot exposed two harness problems. The client mistook MCP notifications for replies and the replay rejected a set selector. We fixed both, changed seeds and used six new sessions for the recorded run. The saved calls include a failed MCP query piped through jq in the smallest fixture.

The original `trial.jsonl` used ten playground objects, offline MCP and a kubectl replay. Omit the size and seed when starting the server to use that fixture. Its counts cover responses only.
