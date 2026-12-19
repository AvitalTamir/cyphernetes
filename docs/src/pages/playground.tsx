import { useEffect, useRef, useState } from "react";
import Layout from "@theme/Layout";
import Link from "@docusaurus/Link";
import { useLocation } from "@docusaurus/router";
import useBaseUrl from "@docusaurus/useBaseUrl";
import useIsBrowser from "@docusaurus/useIsBrowser";
import { challenges, challengeForHash } from "../playground.mjs";
import styles from "./playground.module.css";

type Node = { Kind: string; Namespace: string; Name: string };
type Edge = { From: string; To: string; Type: string; Evidence?: string };
type Result = { Data: object; Graph: { Nodes: Node[]; Edges: Edge[] } };

const symbols: Record<string, string> = {
  Ingress: "M3 12h5c5 0 3-7 8-7h5m-3-3 3 3-3 3M8 12c5 0 3 7 8 7h5m-3-3 3 3-3 3",
  Service: "M9 2h6v6H9zM2 16h6v6H2zm14 0h6v6h-6zM12 8v4m-7 4v-4h14v4",
  Deployment: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zm11 0h7v7h-7z",
  ConfigMap: "M4 3h16v18H4zM8 8h8M8 12h8M8 16h4",
};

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
      minWidth: 164 * Math.max(...rows.map(row => row.length)), minHeight: 86 * rows.length,
    }}>
      <svg className={styles.links} viewBox="0 0 100 100" preserveAspectRatio="none" aria-label="Relationships">
        {Edges?.map((edge, i) => {
          const a = positions.get(edge.From);
          const b = positions.get(edge.To);
          if (!a || !b) return null;
          const mid = (a.y + b.y) / 2;
          return (
            <path key={i} vectorEffect="non-scaling-stroke"
              d={`M${a.x} ${a.y} C${a.x} ${mid} ${b.x} ${mid} ${b.x} ${b.y}`}>
              <title>{edge.Evidence || edge.Type}</title>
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
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d={symbols[n.Kind] || "m12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5m-9 5v10"} />
            </svg>
            <span>{n.Kind}{n.Namespace && " / " + n.Namespace}</span>
            <strong>{n.Name}</strong>
          </div>
        );
      })}
    </div>
  );
}

export default function Playground() {
  const { hash } = useLocation();
  const selected = challengeForHash(useIsBrowser() ? hash : "");
  const workerUrl = useBaseUrl("/playground/worker.js");
  const worker = useRef<Worker | null>(null);
  const pending = useRef(0);
  const [sample, setSample] = useState("");
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const query = drafts[selected.id] ?? selected.query;
  const [yaml, setYaml] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(true);
  const [edited, setEdited] = useState(false);
  const [copyStatus, setCopyStatus] = useState("");

  function run(text: string, manifests: string) {
    if (!worker.current) return;
    setResult(null);
    setError("");
    setBusy(true);
    setEdited(false);
    pending.current++;
    worker.current.postMessage({ yaml: manifests, query: text });
  }

  useEffect(() => {
    const engine = new Worker(workerUrl);
    worker.current = engine;
    engine.onmessage = ({ data }) => {
      if (data.sample) {
        setSample(data.sample);
        setYaml(data.sample);
        return;
      }
      // The worker replies in order. Skip stale results after a quick challenge switch.
      if (!data.fatal && --pending.current > 0) return;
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

  useEffect(() => {
    setCopyStatus("");
    if (sample) run(query, yaml);
    // Run on load and navigation. Edits wait for Run query.
  }, [sample, selected]);

  async function copyPrompt() {
    try {
      await navigator.clipboard.writeText(selected.prompt);
      setCopyStatus("Copied");
    } catch {
      setCopyStatus("Select the prompt to copy it.");
    }
  }

  const disabled = busy || !sample || !worker.current;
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
            <p>Edit the query or shop.yaml, then press Ctrl or ⌘ + Enter. The data stays in your browser.</p>
          </div>
          <nav aria-label="Playground guides">
            <Link to="/docs/language">Language guide</Link>
            <Link to="/docs/mcp">Try with an agent</Link>
          </nav>
        </header>
        <nav className={styles.challenges} aria-label="Challenges">
          {challenges.map((item, i) => (
            <Link key={item.id} id={item.id} to={"/playground#" + item.id}
              aria-current={selected === item ? "location" : undefined}>
              <span aria-hidden="true">0{i + 1}</span> {item.name}
            </Link>
          ))}
        </nav>
        <div className={styles.prompt}>
          <p>{selected.prompt}</p>
          <button onClick={copyPrompt} aria-live="polite">{copyStatus || "Copy prompt"}</button>
        </div>
        <div className={styles.workspace}>
          <section>
            <div className={styles.bar}>
              <label htmlFor="query">Query</label>
              <button className={styles.run} onClick={() => run(query, yaml)}
                title="Run query (Ctrl or ⌘ + Enter)" aria-keyshortcuts="Control+Enter Meta+Enter" disabled={disabled}>
                {busy ? sample ? "Running…" : "Loading engine…" : "Run query"}
              </button>
            </div>
            <textarea id="query" readOnly={!sample} spellCheck={false} rows={6} value={query}
              onChange={e => { setDrafts({...drafts, [selected.id]: e.target.value}); setEdited(true); }} />
            <p className={styles.hint}>{selected.hint}</p>
          </section>
          <section aria-label="Resource graph">
            <div className={styles.bar}>
              Resource graph
              <span aria-live="polite">{edited ? "Edits pending" : result && `${result.Graph.Nodes?.length ?? 0} resource${result.Graph.Nodes?.length === 1 ? "" : "s"}`}</span>
            </div>
            <div className={styles.canvas} tabIndex={0} aria-busy={busy}>
              {error && <p role="alert">{error}</p>}
              {busy && <p role="status">{sample ? "Running query…" : "Loading the local engine…"}</p>}
              {result && <ResourceGraph {...result.Graph} />}
            </div>
            {result?.Graph.Edges?.length > 0 && (
              <details className={styles.evidence}>
                <summary>Why these resources match</summary>
                {result.Graph.Edges.map((edge, i) => (
                  <p key={i}>
                    <strong>{edge.To} → {edge.From}</strong>
                    {edge.Evidence || edge.Type}
                  </p>
                ))}
              </details>
            )}
          </section>
          <section>
            <div className={styles.bar}>
              <label htmlFor="manifests">shop.yaml</label>
              <button disabled={disabled} onClick={() => {
                setDrafts({});
                setYaml(sample);
                run(selected.query, sample);
              }}>Reset demo</button>
            </div>
            <textarea id="manifests" readOnly={!sample} value={yaml} rows={13} spellCheck={false}
              onChange={e => { setYaml(e.target.value); setEdited(true); }} />
          </section>
          <section aria-label="Query results">
            <div className={styles.bar}>Results <span>JSON</span></div>
            <pre tabIndex={0}>{result && JSON.stringify(result.Data, null, 2)}</pre>
          </section>
        </div>
      </main>
    </Layout>
  );
}
