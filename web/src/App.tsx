import React, { useState, useCallback, useRef, useEffect, useMemo } from 'react';
import ThemePicker, { savedTheme } from './components/ThemePicker';
import QueryInput from './components/QueryInput';
import ResultsDisplay from './components/ResultsDisplay';
import GraphVisualization, { GraphNode } from './components/GraphVisualization';
import { executeQuery, loadTrace, QueryResponse } from './api/queryApi';
import { appendQuery, splitQueries } from './utils/queries';
import './App.css';

interface QueryStatus {
  numQueries: number;
  status: 'succeeded' | 'failed';
  time: number;
}

// Keep each projected row, including repeated names and null optional matches.
function combine(results: QueryResponse[]): QueryResponse {
  if (results.length === 1) return results[0];
  const data: Record<string, any> = Object.create(null);
  const graphs = results.map(({result, graph}) => {
    for (const [key, value] of Object.entries(JSON.parse(result))) {
      if (Array.isArray(value)) data[key] = [...(data[key] ?? []), ...value];
      else if (key === 'aggregate' && value) data[key] = { ...data[key], ...value };
      else data[key] = value;
    }
    return graph ? JSON.parse(graph) : {};
  });
  return {
    result: JSON.stringify(data),
    graph: JSON.stringify({
      Nodes: graphs.flatMap(g => g.Nodes ?? []),
      Edges: graphs.flatMap(g => g.Edges ?? []),
    }),
  };
}

function App() {
  const [originalQueryResult, setOriginalQueryResult] = useState<(QueryResponse & { optional?: boolean; trace?: string }) | null>(null);
  const [highlightedNodes, setHighlightedNodes] = useState<Set<GraphNode>>(new Set());
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isPanelOpen, setIsPanelOpen] = useState(true);
  const [queryStatus, setQueryStatus] = useState<QueryStatus | null>(null);
  const graphRef = useRef<{ resetGraph: () => void } | null>(null);
  const [isHistoryModalOpen, setIsHistoryModalOpen] = useState(false);
  const [editor, setEditor] = useState('');
  const [runbook, setRunbook] = useState(false);
  const [namespace, setNamespace] = useState<string>();
  const [refreshing, setRefreshing] = useState(false);
  const timer = useRef<number>();
  const request = useRef(0);
  const [filterManagedFields, setFilterManagedFields] = useState(true);
  const [theme, setTheme] = useState(savedTheme);
  const dark = ['Dark', 'Forest', 'Ocean'].includes(theme);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault();
        setIsHistoryModalOpen(prev => !prev);
      }
    };

    window.addEventListener('keydown', handleKeyDown);

    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, []);

  const stop = useCallback(() => {
    request.current++;
    window.clearTimeout(timer.current);
    setRefreshing(false);
    setIsLoading(false);
  }, []);

  useEffect(() => () => {
    request.current++;
    window.clearTimeout(timer.current);
  }, []);

  const showTrace = useCallback(async (target: string) => {
    stop();
    const id = request.current;
    setIsLoading(true);
    setError(null);
    try {
      const report = await loadTrace(target);
      if (request.current !== id) return;
      graphRef.current?.resetGraph();
      setEditor(report.query.replaceAll('->', '\n  ->').replace(' RETURN ', '\nRETURN '));
      setIsPanelOpen(true);
      setQueryStatus(null);
      setRunbook(false);
      setOriginalQueryResult({
        trace: target,
        result: JSON.stringify({ findings: report.findings }),
        graph: JSON.stringify(report.graph),
      });
    } catch (err) {
      if (request.current === id) setError(String(err));
    } finally {
      if (request.current === id) setIsLoading(false);
    }
  }, [stop]);

  const run = async (text: string, { expand = false, interval = 0 } = {}) => {
    stop();
    const id = request.current;
    const queries = splitQueries(text);
    if (!queries.length) return;
    setError(null);
    setIsPanelOpen(true);
    setIsLoading(true);
    setRefreshing(interval > 0);
    const poll = async () => {
      const start = performance.now();
      try {
        if (interval && (queries.length !== 1 || /^EXPLAIN\b/i.test(queries[0]))) {
          throw new Error('Select a single read query to refresh.');
        }
        const results: QueryResponse[] = [];
        for (const query of queries) {
          const response = runbook || expand || interval ? await executeQuery(query, true) : await executeQuery(query);
          if (request.current !== id) return;
          results.push(response);
        }
        const result = combine(results);
        if (expand && originalQueryResult) {
          result.graph = combine([originalQueryResult, result]).graph;
        }
        setOriginalQueryResult({ ...result, optional: queries.some(q => /\bOPTIONAL\s+MATCH\b/i.test(q)) });
        setQueryStatus({numQueries: queries.length, status: 'succeeded', time: (performance.now() - start) / 1000});
        if (interval) timer.current = window.setTimeout(poll, interval * 1000);
      } catch (err) {
        if (request.current !== id) return;
        setRefreshing(false);
        setError('An error occurred while executing the query: ' + err);
        if (!expand) setOriginalQueryResult(null);
        setQueryStatus({numQueries: queries.length, status: 'failed', time: (performance.now() - start) / 1000});
      } finally {
        if (request.current === id) setIsLoading(false);
      }
    };
    graphRef.current?.resetGraph();
    await poll();
  };

  const changeEditor = (text: string, readOnly?: boolean) => {
    stop();
    setEditor(text);
    if (readOnly === undefined) return;
    // A saved query or history entry has no results until the user runs it.
    setRunbook(readOnly);
    setOriginalQueryResult(null);
    setQueryStatus(null);
    setError(null);
    setHighlightedNodes(new Set());
  };

  const filterResults = useCallback((results: any) => {
    if (!filterManagedFields) {
      return results;
    }

    const filterObject = (obj: any): any => {
      if (Array.isArray(obj)) {
        return obj.map(filterObject);
      } else if (obj && typeof obj === 'object') {
        const newObj: any = {};
        for (const key in obj) {
          if (key === 'metadata') {
            newObj[key] = { ...obj[key] };
            delete newObj[key].managedFields;
          } else {
            newObj[key] = filterObject(obj[key]);
          }
        }
        return newObj;
      }
      return obj;
    };

    const filtered = filterObject(results);

    return filtered;
  }, [filterManagedFields]);

  const filteredResult = useMemo(() => {
    if (!originalQueryResult?.result) return null;

    try {
      const resultData = JSON.parse(originalQueryResult.result);
      let filteredData: any;

      // OPTIONAL MATCH aligns all variables by row, including missing resources.
      if (highlightedNodes.size === 0 || originalQueryResult.optional) {
        filteredData = resultData;
      } else {
        filteredData = {};
        const highlighted = Array.from(highlightedNodes);
        for (const [key, value] of Object.entries(resultData)) {
          if (key === 'aggregate' || !Array.isArray(value)) continue;
          const matches = value.filter(item => {
            if (!item) return false;
            const namespace = item.$?.metadata?.namespace ?? item.metadata?.namespace ?? item.namespace;
            return highlighted.some(node => node.dataRefIds.has(key) && node.name === item.name
              && (namespace == null || node.namespace === namespace)
              && (!item.$?.kind || node.kind.split('.')[0] === item.$.kind));
          });
          if (matches.length) filteredData[key] = matches;
        }
      }

      // Trace findings and scalar projections have no object to filter by.
      if (!Object.keys(filteredData).length) filteredData = resultData;
      const finalFilteredData = filterResults(filteredData);
      return JSON.stringify(finalFilteredData, null, 2);
    } catch (err) {
      console.error('Error filtering results:', err);
      return null;
    }
  }, [originalQueryResult, filterResults, highlightedNodes]);

  return (
    <main className={isPanelOpen ? 'App' : 'App focus-mode'}>
      <QueryInput
        value={editor}
        onChange={changeEditor}
        onTrace={showTrace}
        onNamespaceChange={setNamespace}
        onStop={stop}
        refreshing={refreshing}
        runbook={runbook}
        onSubmit={(query, selected, interval) => run(selected || query, { interval })}
        isLoading={isLoading}
        queryStatus={queryStatus}
        isHistoryModalOpen={isHistoryModalOpen}
        setIsHistoryModalOpen={setIsHistoryModalOpen}
        isPanelOpen={isPanelOpen}
        onShowResults={() => setIsPanelOpen(true)}
        themePicker={<ThemePicker theme={theme} onChange={setTheme} />}
      />
      <section className="graph-panel" aria-label="Relationships">
        <GraphVisualization
          ref={graphRef}
          allNamespaces={namespace === ''}
          dark={dark}
          data={originalQueryResult?.graph ?? null}
          onNodeHover={setHighlightedNodes}
          onExpand={query => {
            setEditor(appendQuery(editor, query));
            setRunbook(true);
            run(query, { expand: true });
          }}
        />
      </section>
      {isPanelOpen && (
        <section className="results-panel" aria-label="Results">
          <div className="panel-head">
            <h2>Results</h2>
            {originalQueryResult?.trace && <span className="trace-target">{originalQueryResult.trace}</span>}
            <button className="tool-button" aria-label="Hide results" title="Hide results" onClick={() => setIsPanelOpen(false)}>
              <svg width="17" height="17" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5">
                <rect x="2" y="3" width="16" height="14" rx="2" /><path d="M12 3v14" />
              </svg>
            </button>
          </div>
          <ResultsDisplay
            result={filteredResult}
            trace={!!originalQueryResult?.trace}
            error={error}
            darkTheme={dark}
            filterManagedFields={filterManagedFields}
            onFilterChange={setFilterManagedFields}
          />
        </section>
      )}
    </main>
  );
}

export default App;
