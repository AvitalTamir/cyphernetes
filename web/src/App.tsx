import React, { useState, useCallback, useRef, useEffect } from 'react';
import QueryInput from './components/QueryInput';
import ResultsDisplay from './components/ResultsDisplay';
import GraphVisualization, { GraphNode } from './components/GraphVisualization';
import { executeQuery, loadTrace, QueryResponse } from './api/queryApi';
import { splitQueries } from './utils/queries';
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
  const [originalQueryResult, setOriginalQueryResult] = useState<QueryResponse | null>(null);
  const [filteredResult, setFilteredResult] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isPanelOpen, setIsPanelOpen] = useState(true);
  const [queryStatus, setQueryStatus] = useState<QueryStatus | null>(null);
  const graphRef = useRef<{ resetGraph: () => void } | null>(null);
  const [isHistoryModalOpen, setIsHistoryModalOpen] = useState(false);
  const [editor, setEditor] = useState('');
  const [runbook, setRunbook] = useState(false);
  const [watching, setWatching] = useState(false);
  const timer = useRef<number>();
  const request = useRef(0);
  const [filterManagedFields, setFilterManagedFields] = useState(true);
  const [darkTheme, setDarkTheme] = useState(false);
  const [format, setFormat] = useState<'yaml' | 'json'>('yaml');
  const [queryTimestamp, setQueryTimestamp] = useState<number>(0);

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

  useEffect(() => {
    if (originalQueryResult && originalQueryResult.result) {
      const resultData = JSON.parse(originalQueryResult.result);
      const filteredData = filterResults(resultData);
      setFilteredResult(JSON.stringify(filteredData, null, 2));
    }
  }, [filterManagedFields, originalQueryResult]);

  const stop = useCallback(() => {
    request.current++;
    window.clearTimeout(timer.current);
    setWatching(false);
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
      setEditor(report.query);
      setQueryStatus(null);
      setRunbook(false);
      setOriginalQueryResult({
        result: JSON.stringify({ findings: report.findings }),
        graph: JSON.stringify(report.graph),
      });
    } catch (err) {
      if (request.current === id) setError(String(err));
    } finally {
      if (request.current === id) setIsLoading(false);
    }
  }, [stop]);

  const run = async (text: string, expand = false) => {
    stop();
    const id = request.current;
    const queries = splitQueries(text);
    if (!queries.length) return;
    setError(null);
    setQueryTimestamp(Date.now());
    setIsLoading(true);
    const poll = async () => {
      const start = performance.now();
      try {
        if (queries.length > 1 && queries.some(q => /^WATCH\b/i.test(q))) {
          throw new Error('Run WATCH on its own. Select the statement or open a new editor.');
        }
        const results: QueryResponse[] = [];
        for (const query of queries) {
          const response = runbook || expand ? await executeQuery(query, true) : await executeQuery(query);
          if (request.current !== id) return;
          results.push(response);
        }
        const result = combine(results);
        if (expand && originalQueryResult) {
          result.graph = combine([originalQueryResult, result]).graph;
        }
        setOriginalQueryResult(result);
        setQueryStatus({numQueries: queries.length, status: 'succeeded', time: (performance.now() - start) / 1000});
        if (result.watch) {
          setWatching(true);
          timer.current = window.setTimeout(poll, 2000);
        }
      } catch (err) {
        if (request.current !== id) return;
        setWatching(false);
        setError('An error occurred while executing the query: ' + err);
        if (!expand) setOriginalQueryResult(null);
        setFilteredResult(null);
        setQueryStatus({numQueries: queries.length, status: 'failed', time: (performance.now() - start) / 1000});
      } finally {
        if (request.current === id) setIsLoading(false);
      }
    };
    graphRef.current?.resetGraph();
    await poll();
  };

  const changeEditor = (text: string, readOnly = runbook) => {
    stop();
    setEditor(text);
    setRunbook(readOnly);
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

  const handleNodeHover = useCallback((highlightedNodes: Set<GraphNode>) => {
    if (!originalQueryResult || !originalQueryResult.result) {
      return;
    }

    try {
      const resultData = JSON.parse(originalQueryResult.result);
      let filteredData: any;

      if (highlightedNodes.size === 0) {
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
              && (!item.$?.kind || node.kind === item.$.kind));
          });
          if (matches.length) filteredData[key] = matches;
        }
      }

      // Trace findings and scalar projections have no object to filter by.
      if (!Object.keys(filteredData).length) filteredData = resultData;
      const finalFilteredData = filterResults(filteredData);
      setFilteredResult(JSON.stringify(finalFilteredData, null, 2));
    } catch (err) {
      console.error('Error filtering results:', err);
    }
  }, [originalQueryResult, filterResults]);

  const hasResults = originalQueryResult && originalQueryResult.result && Object.keys(JSON.parse(originalQueryResult.result)).length > 0;

  return (
    <div className={`App ${!isPanelOpen ? 'left-sidebar-closed' : ''} ${isHistoryModalOpen ? 'history-modal-open' : ''}`}>
      {!isPanelOpen && (
        <button className="toggle-button" onClick={() => {
          setIsPanelOpen(!isPanelOpen);
          setTimeout(() => {
            window.dispatchEvent(new Event('resize'));
          }, 10);
        }}>
          {"→"}
        </button>
      )}
      <div className={`left-panel ${!isPanelOpen ? 'closed' : ''} ${hasResults ? 'has-results' : ''}`}>
        {isPanelOpen && (
          <>
            <button className="toggle-button panel-close-button" onClick={() => {
              setIsPanelOpen(false);
              setTimeout(() => {
                window.dispatchEvent(new Event('resize'));
              }, 10);
            }}>
              {"←"}
            </button>
            <ResultsDisplay 
              result={filteredResult} 
              error={error}
              darkTheme={darkTheme}
              format={format}
              key={`results-${queryTimestamp}`}
            />
            {hasResults && (
              <div>
              <div className="filter-options-container">
                <label className="custom-checkbox small">
                  <input
                    type="checkbox"
                    checked={filterManagedFields}
                    onChange={(e) => setFilterManagedFields(e.target.checked)}
                  />
                  <span className="checkmark"></span>
                  Filter Managed Fields
                </label>
                <label className="custom-checkbox small">
                  <input
                    type="checkbox"
                    checked={darkTheme}
                    onChange={(e) => setDarkTheme(e.target.checked)}
                  />
                  <span className="checkmark"></span>
                  Flat Background
                </label>
              </div>
              <div className="format-selector">
                <label className="custom-radio">
                  <input
                    type="radio"
                    name="format"
                    value="yaml"
                    checked={format === 'yaml'}
                    onChange={(e) => setFormat('yaml')}
                  />
                  <span className="radio-mark"></span>
                  YAML
                </label>
                <label className="custom-radio">
                  <input
                    type="radio"
                    name="format"
                    value="json"
                    checked={format === 'json'}
                    onChange={(e) => setFormat('json')}
                  />
                  <span className="radio-mark"></span>
                  JSON
                </label>
              </div>
            </div>
            )}
          </>
        )}
      </div>
      <div className="right-panel">
        <button className="toggle-button right-toggle" onClick={() => {
            setIsPanelOpen(!isPanelOpen);
            setTimeout(() => {
            window.dispatchEvent(new Event('resize'));
            }, 10);
        }}>
            {"→"}
        </button>
        <div className="query-input">
          <QueryInput
            value={editor}
            onChange={changeEditor}
            onTrace={showTrace}
            onStop={stop}
            watching={watching}
            runbook={runbook}
            onSubmit={(query, selected) => run(selected || query)}
            isLoading={isLoading}
            queryStatus={queryStatus}
            isHistoryModalOpen={isHistoryModalOpen}
            setIsHistoryModalOpen={setIsHistoryModalOpen}
            isPanelOpen={isPanelOpen}
          />
        </div>
        <div className="graph-visualization">
          <GraphVisualization 
            ref={graphRef}
            data={originalQueryResult?.graph ?? null} 
            onNodeHover={handleNodeHover}
            onExpand={query => {
              const previous = editor.trimEnd().replace(/^WATCH\s+/i, '');
              changeEditor(previous ? previous + (previous.endsWith(';') ? '' : ';') + '\n' + query : query, true);
              run(query, true);
            }}
          />
        </div>
      </div>
    </div>
  );
}

export default App;