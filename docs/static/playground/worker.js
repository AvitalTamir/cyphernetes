// Load the Go runtime, engine and example from this directory. User input stays in this worker.
importScripts("wasm_exec.js");

async function load(file) {
  const response = await fetch(file);
  if (!response.ok) throw new Error(`Cannot load ${file} (HTTP ${response.status})`);
  return response;
}

async function start() {
  const go = new Go();
  const [wasm, sample] = await Promise.all([load("cyphernetes.wasm"), load("shop.yaml")]);
  const { instance } = await WebAssembly.instantiate(await wasm.arrayBuffer(), go.importObject);
  go.run(instance).catch(fail);
  self.onmessage = ({ data }) => {
    try {
      self.postMessage(JSON.parse(self.cyphernetesQuery(data.yaml, data.query)));
    } catch (err) {
      fail(err);
    }
  };
  self.postMessage({ sample: await sample.text() });
}

function fail(err) {
  self.postMessage({ error: err.message, fatal: true });
}

start().catch(fail);
