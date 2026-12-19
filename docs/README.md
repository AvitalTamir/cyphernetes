# Cyphernetes documentation

Use Node.js 22, Go 1.24 or later and Make. From this directory, run `npm ci`, then `npm start` to develop or `npm run build` to produce the static site in `build/`.

Start, build and deploy first build the browser engine with `make -C .. playground`. Run that target again after editing Go code during development. The page loads a worker, the matching Go runtime and the compiled module from `static/playground/`. Generated files stay out of Git. The editable example is `static/playground/shop.yaml`.

## Website examples

The homepage diagram and agent instructions use the playground's `#preview` challenge. The Ocean illustration shows the separate `examples/trace/shop.yaml` snapshot. From the repository root, run `make playground && node docs/scripts/test-playground.mjs` to test the worker.

Regenerate both GIFs and their still frames from the actual query and check results with the following commands. The generator needs Menlo or DejaVu Sans Mono. The site itself serves static media and local fonts.

```bash
tools=$(mktemp -d)
npm install --prefix "$tools" @resvg/resvg-js@2.6.2 gifenc@1.0.3
go build -o "$tools/cyphernetes" ./cmd/cyphernetes
NODE_PATH="$tools/node_modules" node docs/scripts/demos.cjs "$tools/cyphernetes"
```

The agent demo displays the graph returned by `explain_relationship` using the equivalent CLI `--graph` output. The CI demo runs both the passing and intentionally failing checks in `examples/checks`.
