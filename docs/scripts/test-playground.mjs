import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { challenges, challengeForHash } from "../src/playground.mjs";

// Run the shipped worker against the local playground assets, including the Go engine.
const require = createRequire(new URL("../static/playground/worker.js", import.meta.url));
globalThis.self = globalThis;
self.importScripts = file => require("./" + file);
self.fetch = async file => new Response(readFileSync(require.resolve("./" + file)));
const { sample, error } = await new Promise(resolve => {
  self.postMessage = resolve;
  require("./worker.js");
});
assert.ok(sample, error);

function run(query, yaml = sample) {
  let response;
  self.postMessage = data => { response = data; };
  self.onmessage({ data: { query, yaml } });
  return response;
}

const [checkout, settings, preview] = challenges.map(c => c.query);
assert.equal(challengeForHash("#checkout").query, checkout);
assert.equal(challengeForHash("#settings").query, settings);
assert.equal(challengeForHash("#preview").query, preview);
assert.equal(challengeForHash("").query, checkout);
assert.equal(challengeForHash("#unknown").query, checkout);
assert.equal(run(checkout).Data.s[0].name, "checkout");
assert.deepEqual(run(checkout, sample.replace("checkuot", "checkout")).Graph.Nodes, []);
assert.deepEqual(run(settings).Data.d.map(d => d.name).sort(), ["catalog", "checkout"]);
assert.equal(run(settings, sample.replace(/ *envFrom:\n *- configMapRef: .*\n/, "")).Graph.Edges.length, 1);
assert.equal(run(preview).Data.d[0].name, "catalog-preview");
assert.deepEqual(run(preview, sample.replace("selector: {app: catalog}", "selector: {app: catalog, track: stable}")).Graph.Nodes, []);
const optional = run("MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod) RETURN s.metadata.name, p.metadata.name");
assert.equal(optional.Data.p[optional.Data.s.findIndex(s => s.name === "checkout")], null);
const indirect = run("MATCH (i:Ingress)-[*2]->(d:Deployment) RETURN d.metadata.name");
assert.deepEqual(indirect.Data.d.map(d => d.name).sort(), ["catalog", "catalog-preview"]);
assert.equal(run("EXPLAIN " + preview).Data.steps[0].clause, "MATCH");
assert.ok(run("EXPLAIN MATCH (p:Pod) DELETE p").error);
assert.ok(run("MATCH (p:Pod) DELETE p").error);
assert.ok(run("IN prod MATCH (p:Pod) RETURN p").error);
assert.ok(run(checkout, "kind: [invalid").error);
assert.equal(run(checkout).Graph.Edges.length, 1);
console.log("Playground queries, manifest edits and read-only checks passed.");
