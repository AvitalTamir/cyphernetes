import React, { useRef, useState, useEffect, useCallback, forwardRef, useImperativeHandle, useMemo } from 'react';
import ForceGraph2D from 'react-force-graph-2d';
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
  source: string;
  target: string;
  type: string;
  evidence: Set<string>;
}

interface GraphData {
  nodes: GraphNode[];
  links: Link[];
}

interface GraphVisualizationProps {
  data: string | null;
  onNodeHover: (highlightedNodes: Set<GraphNode>) => void;
  onExpand?: (query: string) => void;
}

// Kinds are query identifiers, including API-qualified names such as deployments.apps.
const isKind = (value: unknown): value is string =>
  typeof value === 'string' && /^[A-Za-z][A-Za-z0-9]*(?:[.-][A-Za-z][A-Za-z0-9]*)*$/.test(value);

function ExpandNode({ node, onExpand }: { node: GraphNode; onExpand: (query: string) => void }) {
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
    const namespace = node.namespace ? `, namespace: ${JSON.stringify(node.namespace)}` : '';
    onExpand(`MATCH (a:${node.kind} {name: ${JSON.stringify(node.name)}${namespace}})->(b:${kind}) RETURN a, b`);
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

const GraphVisualization = forwardRef<{ resetGraph: () => void }, GraphVisualizationProps>(({ data, onNodeHover, onExpand }, ref) => {
  const fgRef = useRef<any>();
  const containerRef = useRef<HTMLDivElement>(null);
  const [dimensions, setDimensions] = useState({ width: 0, height: 0 });
  const [theme, setTheme] = useState<'dark' | 'light'>('light');

  const updateDimensions = useCallback(() => {
    if (containerRef.current) {
      setDimensions({
        width: containerRef.current.clientWidth,
        height: containerRef.current.clientHeight,
      });
    }
  }, []);

  useEffect(() => {
    updateDimensions();
    window.addEventListener('resize', updateDimensions);
    return () => window.removeEventListener('resize', updateDimensions);
  }, [updateDimensions]);

  const NODE_R = 8;
  const graphData: GraphData = useMemo(() => {
    if (!data) return { nodes: [], links: [] };

    try {
      const parsedData = JSON.parse(data);
      const nodes = new Map<string, GraphNode>();
      for (const node of parsedData.Nodes ?? []) {
        const id = [node.Context, node.Kind, node.Namespace, node.Name].filter(Boolean).join('/');
        const existing = nodes.get(id);
        if (existing) {
          existing.dataRefIds.add(node.Id);
          continue;
        }
        nodes.set(id, {
          id, kind: node.Kind, name: node.Name, namespace: node.Namespace, context: node.Context,
          dataRefIds: new Set([node.Id]), neighbors: [], links: [],
        });
      }

      const links = new Map<string, Link>();
      for (const edge of parsedData.Edges ?? []) {
        const source = nodes.get(edge.From);
        const target = nodes.get(edge.To);
        const key = JSON.stringify([edge.From, edge.To, edge.Type]);
        if (!source || !target) continue;
        // A trace can include several routes to the same backend.
        const link = links.get(key) ?? { source: edge.From, target: edge.To, type: edge.Type, evidence: new Set<string>() };
        if (edge.Evidence) link.evidence.add(edge.Evidence);
        if (links.has(key)) continue;
        links.set(key, link);
        source.neighbors.push(target);
        target.neighbors.push(source);
        source.links.push(link);
        target.links.push(link);
      }

      return { nodes: Array.from(nodes.values()), links: Array.from(links.values()) };
    } catch (error) {
      console.error("Failed to parse graph data:", error);
      return { nodes: [], links: [] };
    }
  }, [data]);

  // Define distinct colors for different node kinds
  const getNodeColor = useCallback((node: any) => {
    // Vibrant color palette for different node kinds
    const colorMap: {[key: string]: string} = {
      'Pod': '#4285F4',         // Google Blue
      'Service': '#34A853',     // Google Green
      'Deployment': '#FBBC05',  // Google Yellow
      'StatefulSet': '#EA4335', // Google Red
      'ConfigMap': '#8E44AD',   // Purple
      'Secret': '#F39C12',      // Orange
      'PersistentVolumeClaim': '#1ABC9C', // Turquoise
      'Ingress': '#E74C3C',     // Bright Red
      'Job': '#3498DB',         // Light Blue
      'CronJob': '#2ECC71',     // Emerald
      'Namespace': '#9B59B6',   // Amethyst
      'ReplicaSet': '#E67E22',  // Carrot
      'DaemonSet': '#16A085',   // Green Sea
      'Endpoint': '#2980B9',    // Belize Hole
      'Node': '#F1C40F',        // Sunflower
    };
    
    return colorMap[node.kind] || (theme === 'dark' ? '#5555aa' : '#aaaaaa');
  }, [theme]);

  const [highlightNodes, setHighlightNodes] = useState(new Set());
  const [highlightLinks, setHighlightLinks] = useState(new Set());
  const [hoverNode, setHoverNode] = useState(null);
  const [selected, setSelected] = useState<GraphNode | null>(null);
  const isHighlightLocked = selected !== null;

  const handleNodeHover = useCallback((node: any) => {
    if (!isHighlightLocked) {
      let newHighlightNodes: Set<GraphNode>;
      if (node) {
        newHighlightNodes = new Set([node, ...(node.neighbors || [])]);
        setHighlightNodes(newHighlightNodes);
        setHighlightLinks(new Set(node.links || []));
      } else {
        newHighlightNodes = new Set();
        setHighlightNodes(newHighlightNodes);
        setHighlightLinks(new Set());
      }
      setHoverNode(node || null);
      onNodeHover(newHighlightNodes);
    }
  }, [onNodeHover, isHighlightLocked]);

  const handleLinkHover = useCallback((link: any) => {
    if (!isHighlightLocked) {
      if (link) {
        const newHighlightNodes = new Set([link.source, link.target]);
        setHighlightNodes(newHighlightNodes);
        setHighlightLinks(new Set([link]));
        onNodeHover(newHighlightNodes);
      } else {
        setHighlightLinks(new Set());
        setHighlightNodes(new Set());
        onNodeHover(new Set());
      }
    }
  }, [onNodeHover, isHighlightLocked]);

  const handleNodeClick = useCallback((node: GraphNode & { x?: number; y?: number }) => {
    const highlighted = new Set([node, ...node.neighbors]);
    setHighlightNodes(highlighted);
    setHighlightLinks(new Set(node.links));
    setSelected(node);
    onNodeHover(highlighted);
    fgRef.current.centerAt(node.x, node.y, 1000);
    fgRef.current.zoom(5, 1000);
  }, [onNodeHover]);

  const nodeCanvasObject = useCallback((node: any, ctx: CanvasRenderingContext2D, globalScale: number) => {
    ctx.save();  // Save the current canvas state
    const isDarkTheme = theme === 'dark';
    const textColor = isDarkTheme ? 'white' : 'black';
    const labelBackgroundColor = isDarkTheme ? 'rgba(0, 0, 0, 0.8)' : 'rgba(255, 255, 255, 0.8)';
    
    // Set global alpha based on highlight state
    ctx.globalAlpha = highlightNodes.size > 0
      ? (highlightNodes.has(node) ? 1 : 0.05)
      : isDarkTheme ? 0.8 : 0.9;

    // Draw the node
    ctx.beginPath();
    ctx.arc(node.x, node.y, NODE_R, 0, 2 * Math.PI, false);
    
    // Create a radial gradient for 3D effect
    const baseColor = getNodeColor(node);  // Use our custom color function
    
    // Ensure coordinates are finite numbers
    const x = isFinite(node.x) ? node.x : 0;
    const y = isFinite(node.y) ? node.y : 0;
    
    try {
      // Adjust light source position for more pronounced 3D effect
      const gradient = ctx.createRadialGradient(
        x - NODE_R/2, y - NODE_R/2, 0,  // Light source position (more pronounced)
        x, y, NODE_R * 1.2  // Slightly larger radius for better edge shading
      );
      
      // Parse the base color to create lighter and darker versions
      let r = 100, g = 100, b = 100; // Default values
      
      if (baseColor && typeof baseColor === 'string') {
        if (baseColor.startsWith('#')) {
          const hex = baseColor.slice(1);
          r = parseInt(hex.slice(0, 2), 16) || r;
          g = parseInt(hex.slice(2, 4), 16) || g;
          b = parseInt(hex.slice(4, 6), 16) || b;
        } else if (baseColor.startsWith('rgb')) {
          const match = baseColor.match(/\d+/g);
          if (match && match.length >= 3) {
            r = parseInt(match[0]) || r;
            g = parseInt(match[1]) || g;
            b = parseInt(match[2]) || b;
          }
        }
      }
      
      // Create lighter and darker versions for gradient with more contrast
      const lighterColor = `rgba(${Math.min(r + 100, 255)}, ${Math.min(g + 100, 255)}, ${Math.min(b + 100, 255)}, 1)`;
      const darkerColor = `rgba(${Math.max(r - 70, 0)}, ${Math.max(g - 70, 0)}, ${Math.max(b - 70, 0)}, 1)`;
      
      // Add color stops to gradient
      gradient.addColorStop(0, lighterColor);
      gradient.addColorStop(0.5, baseColor);
      gradient.addColorStop(1, darkerColor);
      
      ctx.fillStyle = gradient;
    } catch (error) {
      // Fallback to solid color if gradient creation fails
      console.warn("Gradient creation failed, using solid color", error);
      ctx.fillStyle = baseColor;
    }
    
    ctx.fill();

    // Draw highlight ring if needed
    if (highlightNodes.has(node)) {
      ctx.beginPath();
      ctx.arc(node.x, node.y, NODE_R, 0, 2 * Math.PI, false);
      if (isHighlightLocked) {
        ctx.strokeStyle = "rgba(140, 82, 255, 0.7)";  // Purple from the gradient
        ctx.lineWidth = 3;  // Slightly thicker line for locked highlights
      } else {
        // Add glow effect for hover
        if (node === hoverNode) {
          // Pink glow for hovered node
          ctx.shadowColor = '#ff57e6';
          ctx.shadowBlur = 15;
          ctx.strokeStyle = 'rgba(255, 0, 217, 0.94)';
        } else {
          // Light blue for neighbors
          ctx.shadowColor = '#03a9f4';
          ctx.shadowBlur = 10;
          ctx.strokeStyle = 'rgba(3, 169, 244, 0.6)';
        }
        ctx.lineWidth = 2;
      }
      ctx.stroke();
      
      // Reset shadow after drawing
      ctx.shadowColor = 'transparent';
      ctx.shadowBlur = 0;
    }

    // Draw node label
    const label = node.kind.replace(/[^A-Z]/g, '');
    ctx.font = '5px Sans-Serif';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillStyle = textColor;
    ctx.fillText(label, node.x, node.y);

    // Draw full label if highlighted
    if (highlightNodes.has(node)) {
      const fullLabel = node.id;
      const largerFontSize = 14 / globalScale;
      ctx.font = `${largerFontSize}px Sans-Serif`;
      const textWidth = ctx.measureText(fullLabel).width;
      const padding = 6 / globalScale;
      const boxWidth = textWidth + padding * 2;
      const boxHeight = largerFontSize + padding * 2;
      
      const labelX = node.x;
      const labelY = node.y + NODE_R + boxHeight / 2 + 3 / globalScale + 1.5;

      ctx.fillStyle = labelBackgroundColor;
      ctx.fillRect(labelX - boxWidth / 2, labelY - boxHeight / 2, boxWidth, boxHeight);
      ctx.fillStyle = textColor;
      ctx.fillText(fullLabel, labelX, labelY);
      ctx.globalAlpha = 1;
    } else {
        ctx.globalAlpha = isDarkTheme ? 0.05 : 0.1;
    }

    ctx.restore();  // Restore the canvas state
    
  }, [highlightNodes, hoverNode, isHighlightLocked, getNodeColor, theme]);

  const linkCanvasObject = useCallback((link: any, ctx: CanvasRenderingContext2D) => {
    ctx.save();  // Save the current canvas state
    const isDarkTheme = theme === 'dark';
    const linkBaseColor = isDarkTheme ? 'rgba(255, 255, 255, 0.6)' : 'rgba(0, 0, 0, 0.6)';
    const linkHighlightMultiplier = isDarkTheme ? 0.45 : 0.6;
    const linkFadeMultiplier = isDarkTheme ? 0.01 : 0.02;

    ctx.beginPath();
    ctx.moveTo(link.source.x, link.source.y);
    ctx.lineTo(link.target.x, link.target.y);
    ctx.strokeStyle = linkBaseColor;
    ctx.lineWidth = 1;
    
    // Set global alpha based on highlight state
    ctx.globalAlpha = highlightLinks.size > 0
      ? (highlightLinks.has(link) ? linkHighlightMultiplier : linkFadeMultiplier)
      : linkHighlightMultiplier;

    ctx.stroke();

    ctx.restore();  // Restore the canvas state
  }, [highlightLinks, theme]);

  const resetGraph = useCallback(() => {
    setHighlightNodes(new Set());
    setHighlightLinks(new Set());
    setHoverNode(null);
    setSelected(null);
    if (fgRef.current) {
      fgRef.current.centerAt();
      fgRef.current.zoom(1, 1000);
    }
  }, []);

  useEffect(() => {
    if (selected && !graphData.nodes.includes(selected)) resetGraph();
  }, [graphData, selected, resetGraph]);

  const handleCanvasClick = useCallback(() => {
    if (!selected) return;
    resetGraph();
    onNodeHover(new Set());
  }, [selected, resetGraph, onNodeHover]);

  useImperativeHandle(ref, () => ({
    resetGraph
  }));

  const toggleTheme = () => {
    setTheme(prevTheme => (prevTheme === 'dark' ? 'light' : 'dark'));
  };

  return (
    <div ref={containerRef} className={`graph-visualization-container ${theme}-theme`}>
      <button onClick={toggleTheme} className="theme-toggle-button" title={theme === 'dark' ? 'Switch to Light Mode' : 'Switch to Dark Mode'}>
        {theme === 'dark' ? '☀️' : '🌙'}
      </button>
      <div className="graph-visualization" data-testid="graph-container">
        <ForceGraph2D
          ref={fgRef}
          graphData={graphData}
          nodeRelSize={NODE_R}
          autoPauseRedraw={false}
          linkWidth={(link: Link) => highlightLinks.has(link) ? 5 : 1}
          linkDirectionalParticles={4}
          linkDirectionalParticleWidth={(link: Link) => highlightLinks.has(link) ? 4 : 0}
          nodeCanvasObjectMode={() => 'after'}
          nodeCanvasObject={nodeCanvasObject}
          onNodeHover={handleNodeHover}
          onLinkHover={handleLinkHover}
          onNodeClick={handleNodeClick}
          onBackgroundClick={handleCanvasClick}
          linkCanvasObject={linkCanvasObject}
          linkCanvasObjectMode={() => 'after'}
          nodeAutoColorBy="kind"
          height={dimensions.height}
          width={dimensions.width}
          linkColor={theme === 'dark' ? "#ffffff" : "#000000"}
          backgroundColor={theme === 'dark' ? "rgb(18,18,18)" : "rgb(240, 240, 240)"}
          nodeLabel={""}
        />
        {graphData.nodes.length > 0 && (
          <select className="resource-picker" aria-label="Inspect resource" value={selected?.id ?? ''}
            onChange={event => {
              const node = graphData.nodes.find(n => n.id === event.target.value);
              if (node) handleNodeClick(node);
              else handleCanvasClick();
            }}>
            <option value="">Inspect resource…</option>
            {graphData.nodes.map(node => <option key={node.id} value={node.id}>{node.id}</option>)}
          </select>
        )}
        {selected && (
          <aside className="node-inspector" aria-label="Resource details">
            <header>
              <div>
                <span>{[selected.context, selected.namespace, selected.kind].filter(Boolean).join(' / ')}</span>
                <strong>{selected.name}</strong>
              </div>
              <button aria-label="Close details" onClick={handleCanvasClick}>×</button>
            </header>
            {onExpand && !selected.context && selected.name && isKind(selected.kind) &&
              <ExpandNode key={selected.id} node={selected} onExpand={onExpand} />}
            {selected.links.length === 0 ? <span>No connections in this graph.</span> : (
              <ul aria-label="Connections">
                {selected.links.map((link, i) => (
                  <li key={i}>
                    <strong>{selected.neighbors[i].id}</strong>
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
