# Cyphernetes documentation

Use Node.js 22, Go 1.24 or later and Make. From this directory, run `npm ci`, then `npm start` to develop or `npm run build` to produce the static site in `build/`.

Both commands first build the browser engine with `make -C .. playground`. Run that target again after editing Go code during development. The page loads a worker, the matching Go runtime and the compiled module from `static/playground/`. Generated files stay out of Git. The editable example is `static/playground/shop.yaml`.
