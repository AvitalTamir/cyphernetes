import React, { useRef, useState, useEffect, forwardRef, useImperativeHandle, useMemo } from 'react';
import './GraphVisualization.css';

export interface GraphNode {
  id: string;
  kind: string;
  name: string;
  namespace: string;
  context?: string;
  dataRefIds: Set<string>;
  neighbors: GraphNode[];
  links: Link[];
}

interface Link {
  source: GraphNode;
  target: GraphNode;
  type: string;
  evidence: Set<string>;
}

interface GraphData {
  nodes: GraphNode[];
  links: Link[];
}

interface GraphVisualizationProps {
  data: string | null;
  dark?: boolean;
  allNamespaces?: boolean;
  onNodeHover: (highlightedNodes: Set<GraphNode>) => void;
  onExpand?: (query: string) => void;
}

// Kinds are query identifiers, including API-qualified names such as deployments.apps.
const isKind = (value: unknown): value is string =>
  typeof value === 'string' && /^[A-Za-z][A-Za-z0-9]*(?:[.-][A-Za-z][A-Za-z0-9]*)*$/.test(value);

function ExpandNode({ node, allNamespaces, onExpand }: { node: GraphNode; allNamespaces?: boolean; onExpand: (query: string) => void }) {
  const [kinds, setKinds] = useState<string[]>([]);
  const [message, setMessage] = useState('Loading related kinds…');
  const [kind, setKind] = useState('');

  useEffect(() => {
    const request = new AbortController();
    fetch(`/api/relationships?kind=${encodeURIComponent(node.kind)}`, { signal: request.signal })
      .then(response => {
        if (!response.ok) throw new Error();
        return response.json();
      })
      .then(data => {
        setKinds(data.kinds.filter(isKind));
        setMessage('No related kinds available.');
      })
      .catch(() => {
        if (!request.signal.aborted) setMessage('Could not load related kinds.');
      });
    return () => request.abort();
  }, [node.kind]);

  if (!kinds.length) return <span role="status">{message}</span>;
  const expand = () => {
    if (!kinds.includes(kind)) return;
    const ns = node.namespace ? `namespace: ${JSON.stringify(node.namespace)}` : '';
    const source = `name: ${JSON.stringify(node.name)}` + (ns ? ', ' + ns : '');
    const target = ns && !allNamespaces ? ` {${ns}}` : '';
    onExpand(`MATCH (a:${node.kind} {${source}})->(b:${kind}${target}) RETURN a, b`);
  };
  return (
    <div className="node-expand">
      <select aria-label="Related kind" value={kind} onChange={event => setKind(event.target.value)}>
        <option value="" disabled>Choose related kind</option>
        {kinds.map(k => <option key={k}>{k}</option>)}
      </select>
      <button disabled={!kind} onClick={expand}>Expand</button>
    </div>
  );
}

const subjectKinds: Record<string, string> = {
  ROUTE: 'INGRESS', HPA: 'HORIZONTALPODAUTOSCALER', PDB: 'PODDISRUPTIONBUDGET', PVC: 'PERSISTENTVOLUMECLAIM',
  MUTATINGWEBHOOK: 'MUTATINGWEBHOOKCONFIGURATION', VALIDATINGWEBHOOK: 'VALIDATINGWEBHOOKCONFIGURATION',
};

function parseGraph(data: string | null): GraphData {
  const nodes = new Map<string, GraphNode>();
  const links = new Map<string, Link>();
  try {
    const graph = data ? JSON.parse(data) : {};
    for (const node of graph.Nodes ?? []) {
      const id = [node.Context, node.Kind, node.Namespace, node.Name].filter(Boolean).join('/');
      if (!nodes.has(id)) {
        nodes.set(id, {
          id, kind: node.Kind, name: node.Name, namespace: node.Namespace, context: node.Context,
          dataRefIds: new Set(), neighbors: [], links: [],
        });
      }
      nodes.get(id)!.dataRefIds.add(node.Id);
    }
    for (const edge of graph.Edges ?? []) {
      let source = nodes.get(edge.From);
      let target = nodes.get(edge.To);
      if (!source || !target) continue;
      // A trace and a query can report the same relationship in opposite order.
      const [kind, verb] = edge.Type.split('_');
      // CONFIGMAP_INSPEC_DEPLOYMENTS names the referenced object first.
      const reverse = verb === 'INSPEC' ? source.kind.toUpperCase() === kind
        : target.kind.toUpperCase() === (subjectKinds[kind] ?? kind);
      if (reverse) [source, target] = [target, source];
      const key = JSON.stringify([source.id, target.id, edge.Type]);
      let link = links.get(key);
      if (!link) {
        link = { source, target, type: edge.Type, evidence: new Set() };
        links.set(key, link);
        source.neighbors.push(target);
        target.neighbors.push(source);
        source.links.push(link);
        target.links.push(link);
      }
      if (edge.Evidence) link.evidence.add(edge.Evidence);
    }
  } catch {
    return { nodes: [], links: [] };
  }
  return { nodes: Array.from(nodes.values()), links: Array.from(links.values()) };
}

const symbols: Record<string, [number, string]> = {
  Ingress: [1, 'M3 12h5c5 0 3-7 8-7h5m-3-3 3 3-3 3M8 12c5 0 3 7 8 7h5m-3-3 3 3-3 3'],
  Service: [2, 'M9 2h6v6H9zM2 16h6v6H2zm14 0h6v6h-6zM12 8v4m-7 4v-4h14v4'],
  EndpointSlice: [3, 'm12 2 10 5-10 5L2 7zM2 12l10 5 10-5M2 17l10 5 10-5'],
  Pod: [4, 'm12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5m-9 5v10'],
  Event: [5, 'M12 2 1 21h22zM12 9v5m0 3v.2'],
  Deployment: [1, 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zm11 0h7v7h-7z'],
  ConfigMap: [5, 'M4 3h16v18H4zM8 8h8M8 12h8M8 16h4'],
  Node: [3, 'M2 3h20v7H2zm0 11h20v7H2zM6 6v1m0 10v1'],
};

type Point = [number, number];

// Each column is one hop farther from the root. Put the busiest branches
// first, so siblings keep their order across refreshes and zoom levels.
function layout({ nodes, links }: GraphData, vertical: boolean, availableWidth: number) {
  const columns: GraphNode[][] = [];
  const seen = new Set<GraphNode>();
  const priority: Record<string, number> = { Ingress: 0, Service: 1, Deployment: 2 };
  const roots = [...nodes].sort((a, b) => (priority[a.kind] ?? 3) - (priority[b.kind] ?? 3));
  const perColumn = Math.ceil(Math.sqrt(nodes.length / (vertical ? 2 : 1)));
  for (const root of roots) {
    if (seen.has(root)) continue;
    if (!links.length) {
      if (!columns.length || columns[columns.length - 1].length === perColumn) columns.push([]);
      columns[columns.length - 1].push(root);
      continue;
    }
    seen.add(root);
    const queue: [GraphNode, number][] = [[root, 0]];
    for (let i = 0; i < queue.length; i++) {
      const [node, depth] = queue[i];
      (columns[depth] ??= []).push(node);
      for (const neighbor of node.neighbors) {
        if (seen.has(neighbor)) continue;
        seen.add(neighbor);
        queue.push([neighbor, depth + 1]);
      }
    }
  }
  const positions = new Map<GraphNode, Point>();
  const step = vertical ? 96 : Math.max(165, Math.min(200, (availableWidth - 190) / Math.max(1, columns.length - 1)));
  const rows = Math.max(1, ...columns.map(col => col.length));
  const gap = !vertical && rows > 2 ? 134 : 164;
  columns.forEach((col, i) => {
    col.sort((a, b) => b.links.length - a.links.length);
    col.forEach((node, j) => positions.set(node, [
      (i - (columns.length - 1) / 2) * step, (j - (col.length - 1) / 2) * gap,
    ]));
  });
  const length = (columns.length - 1) * step;
  const breadth = (rows - 1) * gap;
  return {
    positions,
    width: vertical ? breadth + 166 : length + 164,
    height: vertical ? length + 62 : breadth + 112,
  };
}

function linkLabel(link: Link) {
  if (link.type === 'ROUTE') {
    const route = Array.from(link.evidence)[0]?.match(/^[^/\s]*(\/\S+) references Service /)?.[1];
    return route && route.length < 15 ? route : 'routes';
  }
  const verb = link.type.split('_')[1];
  return ({ OWN: 'owns', EXPOSE: 'selects', HAS: 'has', TARGET: 'targets', WARNING: 'warning',
    REFERENCE: 'references', INSPEC: 'uses', SCALE: 'scales' } as Record<string, string>)[verb] ?? '';
}

const initialView = { x: 0, y: 0, zoom: 1 };
const GraphVisualization = forwardRef<{ resetGraph: () => void }, GraphVisualizationProps>(
  ({ data, onNodeHover, onExpand, dark, allNamespaces }, ref) => {
  const graph = useMemo(() => parseGraph(data), [data]);
  const canvas = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 850, height: 410 });
  const [view, setView] = useState(initialView);
  const [selected, setSelected] = useState<GraphNode | null>(null);
  const [hover, setHover] = useState<GraphNode | Link | null>(null);
  const drag = useRef<{ x: number; y: number; view: typeof initialView }>();
  const vertical = size.width < 575;
  const { positions, width, height } = useMemo(() => layout(graph, vertical, size.width), [graph, vertical, size.width]);
  const point = (a: number, b: number): Point => vertical ? [b, a] : [a, b];
  const fit = Math.max(.01, Math.min(1.15, (size.width - 26) / width, (size.height - 32) / height));
  const scale = (selected ? Math.max(1, fit) : fit) * view.zoom;
  const active = selected ?? hover;
  const highlighted = related(active);
  const highlightedLinks = new Set(active && 'links' in active ? active.links : [active]);
  const arrow = React.useId();

  useEffect(() => {
    if (!canvas.current || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      if (width && height) setSize({ width, height });
    });
    observer.observe(canvas.current);
    return () => observer.disconnect();
  }, []);

  useImperativeHandle(ref, () => ({ resetGraph: () => inspect(null) }));
  useEffect(() => {
    // A refresh can change the neighbors of the inspected resource.
    if (active) inspect(graph.nodes.find(node => node.id === selected?.id) ?? null);
    else setView(initialView);
  }, [graph]);

  function related(item: GraphNode | Link | null) {
    if (!item) return new Set<GraphNode>();
    return new Set('neighbors' in item ? [item, ...item.neighbors] : [item.source, item.target]);
  }

  function highlight(item: GraphNode | Link | null) {
    setHover(item);
    onNodeHover(related(item));
  }

  function inspect(node: GraphNode | null) {
    setSelected(node);
    highlight(node);
    setView(initialView);
  }

  const focus = selected && positions.get(selected);
  const [focusX, focusY] = focus ? point(...focus) : [vertical ? 52 : 0, vertical ? 0 : 20];
  const x = (size.width - (selected && !vertical ? 300 : 0)) / 2 - focusX * scale + view.x;
  const y = (size.height - (selected && vertical ? size.height / 2 : 0)) / 2 - focusY * scale + view.y;
  const zoom = (factor: number) => setView(prev => ({
    x: prev.x * factor, y: prev.y * factor, zoom: prev.zoom * factor,
  }));

  return (
    <div className="topology" data-dark={dark} onKeyDown={event => { if (event.key === 'Escape') inspect(null); }}>
      <div className="panel-head topology-bar">
        <h2>Relationships</h2>
        <span>{graph.nodes.length} {graph.nodes.length === 1 ? 'resource' : 'resources'}</span>
        {graph.nodes.length > 0 && (
          <select aria-label="Inspect resource" value={selected?.id ?? ''}
            onChange={event => inspect(graph.nodes.find(n => n.id === event.target.value) ?? null)}>
            <option value="">Inspect resource…</option>
            {graph.nodes.map(node => <option key={node.id} value={node.id}>{node.id}</option>)}
          </select>
        )}
      </div>
      <div className="topology-map" data-testid="graph-container" ref={canvas}>
        {!graph.nodes.length ? (
          <div className="topology-empty">
            <strong>{data ? 'No matching resources' : 'Run a query to map resources'}</strong>
            {data ? 'Check the namespace and filters, then try again.' : <code>MATCH (s:Service)-&gt;(p:Pod) RETURN s, p</code>}
          </div>
        ) : <>
          <svg className="topology-diagram" aria-label="Resource map"
            onPointerDown={event => {
              if (event.target !== event.currentTarget) return;
              drag.current = { x: event.clientX, y: event.clientY, view };
              event.currentTarget.setPointerCapture?.(event.pointerId);
            }}
            onPointerMove={event => {
              if (!drag.current) return;
              const { x, y, view } = drag.current;
              setView({ ...view, x: view.x + event.clientX - x, y: view.y + event.clientY - y });
            }}
            onPointerUp={event => {
              if (drag.current && selected && Math.hypot(event.clientX - drag.current.x, event.clientY - drag.current.y) < 3) inspect(null);
              drag.current = undefined;
            }}
            onPointerCancel={() => { drag.current = undefined; }}>
            <defs>
              <marker id={arrow} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
                <path d="M0 0L8 4L0 8Z" fill="var(--edge)" />
              </marker>
            </defs>
            <g transform={`translate(${x} ${y}) scale(${scale})`}>
              {graph.links.map((link, i) => {
                const [a, b] = positions.get(link.source)!;
                const [c, d] = positions.get(link.target)!;
                const sign = c < a ? -1 : 1;
                const bend = vertical ? 34 : 106;
                const middle = a === c ? a + bend : (a + c) / 2;
                const offset = a === c ? Math.sign(bend) * 26 : sign * 26;
                const start = point(a + offset, b), end = point(c + (a === c ? offset : -offset), d);
                const [lx, ly] = point(a === c ? a + (3 * bend + offset) / 4 : middle, (b + d) / 2);
                return (
                  <g key={i} className="topology-link" opacity={!active || highlightedLinks.has(link) ? 1 : .28}
                    onMouseEnter={() => { if (!selected) highlight(link); }}
                    onMouseLeave={() => { if (!selected) highlight(null); }}>
                    <title>{Array.from(link.evidence).join('\n') || link.type}</title>
                    <path d={`M${start} C${point(middle, b)} ${point(middle, d)} ${end}`} markerEnd={`url(#${arrow})`}/>
                    {graph.nodes.length <= 16 && <text x={lx} y={ly + 4}>{linkLabel(link)}</text>}
                  </g>
                );
              })}
              {graph.nodes.map(node => {
                const [nx, ny] = point(...positions.get(node)!);
                const [color, symbol] = symbols[node.kind] ?? symbols.Node;
                const maxChars = vertical ? 16 : 19;
                return (
                  <g key={node.id} transform={`translate(${nx} ${ny})`} className="topology-resource"
                    style={{ color: `var(--node-${color})` }} opacity={!active || highlighted.has(node) ? 1 : .4}
                    role="button" tabIndex={0} aria-label={node.id} aria-pressed={selected === node}
                    onClick={() => inspect(node)}
                    onKeyDown={e => {
                      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); inspect(node); }
                    }}
                    onMouseEnter={() => { if (!selected) highlight(node); }}
                    onMouseLeave={() => { if (!selected) highlight(null); }}>
                    <title>{node.id}</title>
                    <path className="topology-hex" d="M0-26 22.5-13V13L0 26-22.5 13V-13Z" />
                    <path className="topology-symbol" d={symbol} transform="translate(-12 -12)" />
                    <g transform={vertical ? 'translate(31 -3)' : 'translate(0 46)'} textAnchor={vertical ? 'start' : 'middle'}>
                      <text>{node.name.length > maxChars ? node.name.slice(0, maxChars - 1) + '…' : node.name}</text>
                      <text y="17" className="topology-kind">{node.kind}</text>
                    </g>
                  </g>
                );
              })}
            </g>
          </svg>
          <div className="topology-tools">
            <button aria-label="Zoom out" title="Zoom out" disabled={view.zoom < .55} onClick={() => zoom(.8)}>−</button>
            <button aria-label="Zoom in" title="Zoom in" disabled={scale > 3} onClick={() => zoom(1.25)}>+</button>
            <button aria-label="Fit view" title="Fit view" onClick={() => inspect(null)}>
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5">
                <path d="M1.5 6V1.5H6M10 1.5h4.5V6M14.5 10v4.5H10M6 14.5H1.5V10" />
              </svg>
            </button>
          </div>
        </>}
        {selected && (
          <aside className="node-inspector" aria-label="Resource details">
            <header>
              <div>
                <span>{[selected.context, selected.namespace, selected.kind].filter(Boolean).join(' / ')}</span>
                <strong>{selected.name}</strong>
              </div>
              <button aria-label="Close details" onClick={() => inspect(null)}>×</button>
            </header>
            {onExpand && !selected.context && selected.name && isKind(selected.kind) &&
              <ExpandNode key={selected.id} node={selected} allNamespaces={allNamespaces} onExpand={onExpand} />}
            {selected.links.length === 0 ? <span>No connections in this graph.</span> : (
              <ul aria-label="Connections">
                {selected.links.map((link, i) => (
                  <li key={i}>
                    <button onClick={() => inspect(selected.neighbors[i])}>{selected.neighbors[i].id}</button>
                    {link.evidence.size > 0
                      ? Array.from(link.evidence, text => <span key={text}>{text}</span>)
                      : <span>{link.type.replace(/_/g, ' ').toLowerCase()}</span>}
                  </li>
                ))}
              </ul>
            )}
          </aside>
        )}
      </div>
    </div>
  );
});

export default GraphVisualization;
