// Rebuild the two animated examples from the v1 fixtures. See docs/README.md.
const { execFileSync, spawnSync } = require("node:child_process");
const { writeFileSync } = require("node:fs");
const { resolve } = require("node:path");
const { Resvg } = require("@resvg/resvg-js");
const { GIFEncoder, quantize, applyPalette } = require("gifenc");
const assert = require("node:assert/strict");

const bin = resolve(process.argv[2]);
const ink = "#e5efff", mint = "#72e6c3", blue = "#98c4ff", coral = "#ffa58f";

function animate(name, lines) {
  const gif = GIFEncoder();
  let body = "";
  for (const [i, [line, color = ink]] of lines.entries()) {
    assert.ok(line.length < 67, line);
    const text = line.replaceAll("&", "&amp;").replaceAll("<", "&lt;");
    body += `<text x="26" y="${39 + i * 25}" fill="${color}">${text}</text>`;
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="620" viewBox="0 0 640 310">
      <rect width="640" height="310" fill="#102540"/>
      <g font-family="Menlo, DejaVu Sans Mono" font-size="14.5" xml:space="preserve">${body}</g></svg>`;
    const frame = new Resvg(svg).render();
    const last = i === lines.length - 1;
    const palette = quantize(frame.pixels, 128);
    gif.writeFrame(applyPalette(frame.pixels, palette), frame.width, frame.height, {
      palette, delay: last ? 5200 : line.startsWith("$") || i === 0 ? 950 : 370,
    });
    if (last) writeFileSync(`docs/static/img/${name}.png`, frame.asPng());
  }
  gif.finish();
  writeFileSync(`docs/static/img/${name}.gif`, gif.bytes());
}

async function main() {
  const { challenges } = await import("../src/playground.mjs");
  const { query } = challenges[2];
  const args = ["query", "-f", "docs/static/playground/shop.yaml", "--graph", query];
  const { Graph } = JSON.parse(execFileSync(bin, args, { encoding: "utf8" }));
  const node = kind => Graph.Nodes.find(n => n.Kind === kind).Name;
  const evidence = type => Graph.Edges.find(e => e.Type === type).Evidence;
  const backend = evidence("ROUTE").split(" matches ");
  const labels = evidence("SERVICE_EXPOSE_DEPLOYMENT").split(" contains ");
  animate("preview", [
    ["explain_relationship", mint],
    ...query.split("\n").map(line => [line]),
    [""],
    [[node("Ingress"), node("Service"), node("Deployment")].join("  →  "), mint],
    [backend[0], blue], ["  matches " + backend[1]],
    [labels[0], blue], ["  contains " + labels[1]],
  ]);

  const options = { cwd: "examples/checks", encoding: "utf8" };
  const before = execFileSync(bin, ["check", "before"], options);
  const after = spawnSync(bin, ["check", "after", "--base", "before"], options);
  assert.equal(after.status, 1);
  const failures = after.stdout.trim().split("\n").flatMap(line => line.split(/ (?=-> Deployment)/));
  animate("checks", [
    ["$ cyphernetes check before", blue],
    ...before.trim().split("\n").map(line => [line, mint]),
    ["$ cyphernetes check after --base before", blue],
    ...failures.map(line => [line.startsWith("->") ? "    " + line : line, line.startsWith("FAIL") ? coral : ink]),
    [after.stderr.trim(), coral],
  ]);
}

main();
