import { useState } from "react";
import Layout from "@theme/Layout";
import Link from "@docusaurus/Link";
import { challenges } from "../playground.mjs";
import styles from "./index.module.css";

const demos = [
  {
    name: "Agent query",
    file: "preview",
    title: "Why can traffic reach preview?",
    body: <>The <code>catalog</code> Service selects every Pod with <code>app: catalog</code>. Both the stable and preview Deployments use that label. Add <code>track: stable</code> to the selector and run the query again.</>,
    link: "/playground#preview",
    action: "Test the selector",
    caption: "MCP · explain_relationship",
    alt: "The query follows store to catalog and catalog-preview. The Ingress backend matches the Service name. The preview Pod template has the app label catalog.",
  },
  {
    name: "CI check",
    file: "checks",
    title: "Catch a routing change before it ships.",
    body: <>A proposed selector change would match the preview Deployment and drop the stable one. Two saved queries catch both changes in CI.</>,
    link: "/docs/checks",
    action: "Add a check to CI",
    caption: "CLI · examples/checks",
    alt: "Both checks pass on the original manifests. The proposed change opens a path to catalog-preview and removes the path to catalog-stable.",
  },
];

function Demo() {
  const [index, setIndex] = useState(0);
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
          <figcaption>{demo.caption}</figcaption>
          <picture>
            <source media="(prefers-reduced-motion: reduce)" srcSet={`/img/${demo.file}.png`} />
            <img width="1280" height="620" alt={demo.alt} src={`/img/${demo.file}.gif`} />
          </picture>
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
              <p>Give your agent read-only access to a cluster or local YAML through MCP. One query traces a route from Ingress to Deployment and shows the fields that connect them.</p>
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
            <h2>Find the broken backend.</h2>
            <p>The checkout Pod failed its readiness probe with HTTP 503. The offers route points to a missing Service. Inspect both paths in the web client and save your queries as a runbook.</p>
            <Link className={styles.textLink} to="/docs/trace#continue-in-the-browser">Run the checkout example</Link>
          </div>
          <img src="/img/investigation.svg" loading="lazy" width="1200" height="700"
            alt="The web client shows two issues on the shop Ingress. The offers Service is missing and the checkout Pod failed its readiness probe with HTTP 503."/>
        </section>
        <section className={styles.practice}>
          <div className={styles.split}>
            <div>
              <h2>Try it without a cluster.</h2>
              <p>Edit the sample manifests and run queries in your browser. Each example includes a prompt for your agent.</p>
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
