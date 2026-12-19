import { useEffect, useRef, useState } from "react";
import Layout from "@theme/Layout";
import Link from "@docusaurus/Link";
import useBaseUrl from "@docusaurus/useBaseUrl";
import { challenges } from "../playground.mjs";
import styles from "./playground.module.css";

type Node = { Kind: string; Namespace: string; Name: string };
type Edge = { From: string; To: string; Type: string };
type Result = { Data: object; Graph: { Nodes: Node[]; Edges: Edge[] } };

function nodeKey(node: Node) {
  return [node.Kind, node.Namespace, node.Name].filter(Boolean).join("/");
}

function ResourceGraph({ Nodes, Edges }: Result["Graph"]) {
  if (!Nodes?.length) return <p>No matching resources</p>;
  if (Nodes.length > 50) return <p>Showing JSON only. Add LIMIT to draw a smaller graph.</p>;

  // Lay out paths by depth. Start a new row if the remaining links form a cycle.
  const pending = new Set(Nodes.map(nodeKey));
  const rows: string[][] = [];
  while (pending.size) {
    const children = new Set((Edges ?? []).filter(e => pending.has(e.To)).map(e => e.From));
    const row = Array.from(pending).filter(key => !children.has(key));
    if (!row.length) row.push(pending.values().next().value);
    rows.push(row);
    row.forEach(key => pending.delete(key));
  }
  const positions = new Map<string, { x: number; y: number }>();
  rows.forEach((row, y) => row.forEach((key, x) => positions.set(key, {
    x: (x + 0.5) * 100 / row.length, y: (y + 0.5) * 100 / rows.length,
  })));

  return (
    <div className={styles.map} style={{
      minWidth: 148 * Math.max(...rows.map(row => row.length)), minHeight: 90 * rows.length,
    }}>
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-label="Relationships">
        {Edges?.map((edge, i) => {
          const a = positions.get(edge.From);
          const b = positions.get(edge.To);
          if (!a || !b) return null;
          const mid = (a.y + b.y) / 2;
          return (
            <path key={i} vectorEffect="non-scaling-stroke"
              d={`M${a.x} ${a.y} C${a.x} ${mid} ${b.x} ${mid} ${b.x} ${b.y}`}>
              <title>{edge.Type}</title>
            </path>
          );
        })}
      </svg>
      {Nodes.map(n => {
        const key = nodeKey(n);
        const { x, y } = positions.get(key)!;
        return (
          <div key={key} className={styles.node} data-kind={n.Kind}
            style={{left: x + "%", top: y + "%"}} title={key}>
            <span>{n.Kind}</span>
            <strong>{n.Name}</strong>
            {n.Namespace && <small>{n.Namespace}</small>}
          </div>
        );
      })}
    </div>
  );
}

export default function Playground() {
  const workerUrl = useBaseUrl("/playground/worker.js");
  const worker = useRef<Worker | null>(null);
  const sample = useRef("");
  const [selected, setSelected] = useState(0);
  const [query, setQuery] = useState(challenges[0].query);
  const [yaml, setYaml] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(true);
  const [edited, setEdited] = useState(false);

  function run(text: string, manifests: string) {
    setResult(null);
    setError("");
    setBusy(true);
    setEdited(false);
    worker.current?.postMessage({ yaml: manifests, query: text });
  }

  useEffect(() => {
    const engine = new Worker(workerUrl);
    worker.current = engine;
    engine.onmessage = ({ data }) => {
      if (data.sample) {
        sample.current = data.sample;
        setYaml(data.sample);
        run(challenges[0].query, data.sample);
        return;
      }
      if (data.fatal) worker.current = null;
      if (data.error) setError(data.error);
      else setResult(data);
      setBusy(false);
    };
    engine.onerror = () => {
      worker.current = null;
      setError("Could not load the query engine. Reload the page to try again.");
      setBusy(false);
    };
    return () => engine.terminate();
  }, [workerUrl]);

  function select(index: number, manifests = yaml) {
    const text = challenges[index].query;
    setSelected(index);
    setQuery(text);
    setYaml(manifests);
    run(text, manifests);
  }

  const disabled = busy || !worker.current;
  return (
    <Layout title="Query playground" description="Try Cyphernetes against sample Kubernetes manifests in your browser.">
      <main className={styles.page} onKeyDown={event => {
        if ((event.metaKey || event.ctrlKey) && event.key === "Enter" && !disabled) {
          event.preventDefault();
          run(query, yaml);
        }
      }}>
        <header className={styles.heading}>
          <div>
            <h1>Query playground</h1>
            <p>Explore a sample shop. Queries run in your browser without a cluster.</p>
          </div>
          <Link to="/docs/language">Language guide ↗</Link>
        </header>
        <div className={styles.challenges} role="group" aria-label="Challenges">
          {challenges.map((item, i) => (
            <button key={item.name} aria-pressed={selected === i} disabled={disabled}
              onClick={() => select(i)}>
              <span>0{i + 1}</span> {item.name}
            </button>
          ))}
        </div>
        <p className={styles.hint}>{challenges[selected].hint}</p>
        <div className={styles.workspace}>
          <section>
            <div className={styles.bar}>
              <label htmlFor="query">Query</label>
              <button className={styles.run} onClick={() => run(query, yaml)}
                title="Run query (Ctrl or ⌘ + Enter)" disabled={disabled}>
                {busy ? sample.current ? "Running…" : "Loading engine…" : "▶  Run query"}
              </button>
            </div>
            <textarea id="query" readOnly={!sample.current} spellCheck={false} rows={8} value={query}
              onChange={e => { setQuery(e.target.value); setEdited(true); }} />
          </section>
          <section>
            <div className={styles.bar}>
              Resource graph
              <span aria-live="polite">{edited ? "Edits pending" : result && `${result.Graph.Nodes?.length ?? 0} resource${result.Graph.Nodes?.length === 1 ? "" : "s"}`}</span>
            </div>
            <div className={styles.canvas}>
              {error && <p role="alert">{error}</p>}
              {busy && <p role="status">{sample.current ? "Running query…" : "Loading the local engine…"}</p>}
              {result && <ResourceGraph {...result.Graph} />}
            </div>
          </section>
          <section>
            <div className={styles.bar}>
              <label htmlFor="manifests">shop.yaml</label>
              <button disabled={disabled} onClick={() => select(selected, sample.current)}>Reset demo</button>
            </div>
            <textarea id="manifests" readOnly={!sample.current} value={yaml} rows={13} spellCheck={false}
              onChange={e => { setYaml(e.target.value); setEdited(true); }} />
          </section>
          <section>
            <div className={styles.bar}>Results <span>JSON</span></div>
            <pre>{result && JSON.stringify(result.Data, null, 2)}</pre>
          </section>
        </div>
      </main>
    </Layout>
  );
}
