import { useEffect, useState } from "react";
import Layout from "@theme/Layout";
import Link from "@docusaurus/Link";
import { challenges } from "../playground.mjs";
import styles from "./index.module.css";

const demos = [
  {
    name: "Agent query",
    file: "preview",
    title: "Why can the storefront reach a preview build?",
    body: <>The <code>store</code> Ingress points to the <code>catalog</code> Service. Its selector matches both Deployments. Ask your agent to show the fields behind each connection, then add <code>track: stable</code> in the playground and rerun the query.</>,
    link: "/playground#preview",
    action: "Test the selector",
    caption: "MCP · explain_relationship",
    alt: "The query follows store to catalog and catalog-preview. The Ingress backend matches the Service name. The preview Pod template has the app label catalog.",
  },
  {
    name: "CI check",
    file: "checks",
    title: "Catch a routing change before it ships.",
    body: <>Save a query that forbids paths to preview and one that requires a path to stable. In this example, changing a single Service selector breaks both checks. The command prints the affected paths and exits with a failure.</>,
    link: "/docs/checks",
    action: "Add a check to CI",
    caption: "CLI · examples/checks",
    alt: "Both checks pass on the original manifests. The proposed change opens a path to catalog-preview and removes the path to catalog-stable.",
  },
];

function Demo() {
  const [index, setIndex] = useState(0);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const sync = () => setPlaying(!motion.matches);
    sync();
    motion.addEventListener("change", sync);
    return () => motion.removeEventListener("change", sync);
  }, []);
  const demo = demos[index];
  return (
    <section className={styles.demo} aria-label="Worked examples">
      <div className={styles.split}>
        <div>
          <div className={styles.switcher} role="group" aria-label="Example">
            {demos.map(({ name }, i) => (
              <button key={name} aria-pressed={i === index} onClick={() => setIndex(i)}>{name}</button>
            ))}
          </div>
          <h2>{demo.title}</h2>
          <p>{demo.body}</p>
          <Link className={styles.textLink} to={demo.link}>{demo.action}</Link>
        </div>
        <figure className={styles.recording}>
          <figcaption>
            <span>{demo.caption}</span>
            <button onClick={() => setPlaying(!playing)}>{playing ? "Show final output" : "Play demo"}</button>
          </figcaption>
          <img width="1280" height="620" alt={demo.alt}
            src={`/img/${demo.file}.${playing ? "gif" : "png"}`} />
        </figure>
      </div>
    </section>
  );
}

export default function Home() {
  return (
    <Layout title="Kubernetes graphs for AI agents"
      description="Query Kubernetes relationships with Cyphernetes. Connect a read-only MCP server, try real manifests in your browser and check routes in CI.">
      <main className={styles.home}>
        <section className={styles.hero}>
          <div className={styles.split}>
            <div>
              <h1>Kubernetes graphs for AI agents</h1>
              <p>Cyphernetes lets your agent follow connections between Kubernetes resources. Give it read-only MCP tools to query a cluster or local YAML and show which fields connect each hop.</p>
              <div className={styles.actions}>
                <Link className={styles.primary} to="/docs/mcp">Connect an agent</Link>
                <Link className={styles.secondary} to="/playground#preview">
                  <svg viewBox="0 0 16 16" width="15" height="15" fill="currentColor" aria-hidden="true"><path d="M3 1 15 8 3 15Z"/></svg>
                  Open playground
                </Link>
              </div>
            </div>
            <img className={styles.route} src="/img/catalog.svg" width="680" height="480"
              alt="The store Ingress points to the catalog Service. The app selector matches both the catalog and catalog-preview Deployments."/>
          </div>
        </section>
        <Demo />
        <section className={styles.client}>
          <div className={styles.clientHeading}>
            <h2>Follow a failing request.</h2>
            <p>Trace an Ingress to its Services, EndpointSlices and Pods. Inspect a readiness failure, expand a branch and save the queries as a runbook.</p>
            <Link className={styles.textLink} to="/docs/trace#continue-in-the-browser">Open the checkout trace locally</Link>
          </div>
          <img src="/img/investigation.svg" loading="lazy" width="1200" height="700"
            alt="The web client shows two issues on the shop Ingress. The offers Service is missing and the checkout Pod failed its readiness probe with HTTP 503."/>
        </section>
        <section className={styles.practice}>
          <div className={styles.split}>
            <div>
              <h2>Try it without a cluster.</h2>
              <p>The playground runs the Go engine in your browser. Edit a manifest, follow the graph and copy the same question into your MCP client.</p>
              <Link className={styles.textLink} to="/docs/mcp#small-agent-comparison">See the agent trial with kubectl</Link>
            </div>
            <nav aria-label="Playground examples">
              {challenges.map(item => (
                <Link key={item.id} to={"/playground#" + item.id}>
                  <strong>{item.name}</strong>
                  <span>{item.prompt.split("?")[0]}?</span>
                </Link>
              ))}
            </nav>
          </div>
        </section>
      </main>
    </Layout>
  );
}
