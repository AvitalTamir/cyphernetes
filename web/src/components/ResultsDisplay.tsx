import { useId, useMemo, useState } from 'react';
import { Light as SyntaxHighlighter } from 'react-syntax-highlighter';
import json from 'react-syntax-highlighter/dist/esm/languages/hljs/json';
import yaml from 'react-syntax-highlighter/dist/esm/languages/hljs/yaml';
import { dump } from 'js-yaml';
import './ResultsDisplay.css';

SyntaxHighlighter.registerLanguage('json', json);
SyntaxHighlighter.registerLanguage('yaml', yaml);

type Format = 'yaml' | 'json';
type View = Format | 'findings';
type Finding = { resource: string; status: 'warning' | 'unknown' | 'ok'; message: string };
type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };

interface ResultsDisplayProps {
  result: string | null;
  trace?: boolean;
  error: string | null;
  message?: string | null;
  darkTheme: boolean;
  format?: Format;
  filterManagedFields?: boolean;
  onFilterChange?: (hide: boolean) => void;
}

function StatusIcon({ status }: { status: Finding['status'] }) {
  return (
    <svg className={`result-icon result-${status}`} role="img" aria-label={status}
      width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor"
      strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
      {status === 'warning' ? <path d="M10 2 19 18H1L10 2Zm0 5.5v4m0 3v.1" /> : <>
        <circle cx="10" cy="10" r="8" />
        <path d={status === 'ok' ? 'm6 10 2.8 2.8L14 7.3' : 'M7.7 7.7a2.3 2.3 0 1 1 3.6 1.9c-.9.6-1.3.9-1.3 2m0 2.5v.1'} />
      </>}
    </svg>
  );
}

// Keep the path to each match and the names of the resources containing it.
function search(value: JsonValue, term: string): JsonValue | undefined {
  if (!term) return value;
  if (value === null || typeof value !== 'object') {
    return String(value).toLowerCase().includes(term) ? value : undefined;
  }
  if (Array.isArray(value)) {
    const matches = value.map(v => search(v, term)).filter((v): v is JsonValue => v !== undefined);
    return matches.length ? matches : undefined;
  }
  const matches: Record<string, JsonValue> = Object.create(null);
  for (const [key, child] of Object.entries(value)) {
    const match = key.toLowerCase().includes(term) ? child : search(child, term);
    if (match !== undefined) matches[key] = match;
  }
  if (!Object.keys(matches).length) return undefined;
  return typeof value.name === 'string' ? { name: value.name, ...matches } : matches;
}

function isFinding(item: JsonValue): item is Finding {
  return !!item && typeof item === 'object' && !Array.isArray(item) &&
    typeof item.message === 'string' && typeof item.resource === 'string' &&
    (item.status === 'warning' || item.status === 'unknown' || item.status === 'ok');
}

export default function ResultsDisplay(props: ResultsDisplayProps) {
  const { result, error, message, format = 'yaml' } = props;
  const data = useMemo<JsonValue | undefined>(() => {
    if (result) {
      try { return JSON.parse(result); } catch { return undefined; }
    }
  }, [result]);

  if (error) return <div className="results-notice" role="alert"><StatusIcon status="warning" />{error}</div>;
  if (data === undefined) {
    return <div className="results-notice" role="status">
      {message || result || <div><strong>No results yet</strong><p>Run a query to see matching resources.</p></div>}
    </div>;
  }
  const list = props.trace && data && typeof data === 'object' && !Array.isArray(data) ? data.findings : null;
  const findings = Array.isArray(list) && list.every(isFinding) ? list : undefined;
  const initial = findings ? 'findings' : format;
  return <ResultViews key={initial} {...props} initial={initial} findings={findings} data={data} />;
}

function ResultViews({ data, initial, findings, result, message, darkTheme, filterManagedFields, onFilterChange }:
  ResultsDisplayProps & { data: JsonValue; initial: View; findings?: Finding[] }) {
  const id = useId();
  const [view, setView] = useState(initial);
  const [query, setQuery] = useState('');
  const term = query.trim().toLowerCase();
  const tabs: View[] = findings ? ['findings', 'yaml', 'json'] : ['yaml', 'json'];
  const source = useMemo(() => {
    if (view === 'findings') return;
    const matches = search(data, term);
    if (matches === undefined) return;
    return view === 'yaml' ? dump(matches, { lineWidth: -1 }) : JSON.stringify(matches, null, 2);
  }, [data, term, view]);
  const rows = view === 'findings' && findings?.filter(f =>
    [f.resource, f.status, f.message].some(text => text.toLowerCase().includes(term)));
  const showFilter = view !== 'findings' && onFilterChange && filterManagedFields !== undefined &&
    result?.includes('"metadata"');

  return (
    <div className="results-display" style={{ colorScheme: darkTheme ? 'dark' : 'light' }}>
      <div className="results-tabs">
        <div role="tablist" aria-label="Result view">
          {tabs.map((tab, index) => (
            <button key={tab} type="button" role="tab" id={`${id}-${tab}`} aria-selected={view === tab}
              tabIndex={view === tab ? 0 : -1} aria-controls={id} onClick={() => setView(tab)}
              onKeyDown={e => {
                if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
                e.preventDefault();
                const next = tabs[(index + (e.key === 'ArrowLeft' ? -1 : 1) + tabs.length) % tabs.length];
                setView(next);
                document.getElementById(`${id}-${next}`)?.focus();
              }}>
              {tab === 'findings' ? 'Trace checks' : tab.toUpperCase()}
            </button>
          ))}
        </div>
        {showFilter && <label>
          <input type="checkbox" checked={filterManagedFields} onChange={e => onFilterChange?.(e.target.checked)} />
          Hide managed fields
        </label>}
      </div>
      <label className="results-search">
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true">
          <circle cx="6.5" cy="6.5" r="5" /><path d="m10 10 4.5 4.5" />
        </svg>
        <input type="search" value={query} onChange={e => setQuery(e.target.value)}
          aria-label="Search results" placeholder={view === 'findings' ? 'Search trace checks…' : 'Search results...'} />
      </label>
      <div key={view} id={id} role="tabpanel" aria-labelledby={`${id}-${view}`} className="results-content" tabIndex={0}>
        {message && <p role="status" className="results-notice">{message}</p>}
        {rows && rows.length > 0 ? (
          <ul className="result-findings">
            {rows.map((f, index) => (
              <li key={index}>
                <StatusIcon status={f.status} />
                <div><strong>{f.resource}</strong><p>{f.message}</p></div>
              </li>
            ))}
          </ul>
        ) : source !== undefined ? (
          <SyntaxHighlighter wrapLongLines lineProps={() => ({})} language={view} useInlineStyles={false}>{source}</SyntaxHighlighter>
        ) : <p className="results-notice" role="status">{term ? 'No matching results' : 'No trace checks'}</p>}
      </div>
    </div>
  );
}
