import React, { useState, useRef, KeyboardEvent, useEffect, useLayoutEffect, useCallback } from 'react';
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter';
import { fetchAutocompleteSuggestions } from '../api/queryApi';
import cyphernetes, { CYPHER_LANGUAGE } from '../utils/cypherHighlight';
import Runbooks from './Runbooks';
import HistoryModal from './HistoryModal';
import './QueryInput.css';

// Register a Cypher grammar that highlights both single-line (//) and
// multi-line (/* */) comments.
SyntaxHighlighter.registerLanguage(CYPHER_LANGUAGE, cyphernetes);

interface QueryInputProps {
  onSubmit: (query: string, selectedText: string | null, interval: number) => void;
  value?: string;
  onChange?: (value: string, runbook?: boolean) => void;
  onTrace?: (target: string) => void;
  onNamespaceChange?: (namespace: string) => void;
  onStop?: () => void;
  refreshing?: boolean;
  runbook?: boolean;
  isLoading: boolean;
  queryStatus: {
    numQueries: number;
    status: 'succeeded' | 'failed';
    time: number;
  } | null;
  isHistoryModalOpen: boolean;
  setIsHistoryModalOpen: (isOpen: boolean) => void;
  isPanelOpen: boolean;
  onShowResults?: () => void;
  themePicker?: React.ReactNode;
}

interface ContextInfo {
  context: string;
  namespace: string;
  trace?: string;
  offline?: boolean;
}

const intervalLabel = (seconds: number) => seconds === 60 ? '1m' : seconds + 's';

const QueryInput: React.FC<QueryInputProps> = ({
  onSubmit,
  isLoading,
  queryStatus,
  isHistoryModalOpen,
  setIsHistoryModalOpen,
  isPanelOpen, onShowResults, themePicker, value, onChange, onTrace, onNamespaceChange, onStop, refreshing, runbook
}) => {
  const [localQuery, setLocalQuery] = useState('');
  const query = value ?? localQuery;
  const editorText = query.replace(/\r\n?/g, '\n');
  const setQuery = onChange ?? setLocalQuery;
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [cursorPosition, setCursorPosition] = useState(0);
  const [selectedSuggestionIndex, setSelectedSuggestionIndex] = useState(-1);
  const [isFocused, setIsFocused] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const [suggestionsPosition, setSuggestionsPosition] = useState({ top: 0, left: 0 });

  const [queryHistory, setQueryHistory] = useState<string[]>([]);

  const [contextInfo, setContextInfo] = useState<ContextInfo | null>(null);

  const [interval, setIntervalSeconds] = useState(2);
  const intervalMenu = useRef<HTMLDetailsElement>(null);
  const [isDryRunMode, setIsDryRunMode] = useState(false);

  // Namespace selector state
  const [namespaces, setNamespaces] = useState<string[]>([]);
  const [isNamespaceSelectorOpen, setIsNamespaceSelectorOpen] = useState(false);
  const [namespaceFilter, setNamespaceFilter] = useState('');
  const namespaceSelectorRef = useRef<HTMLDivElement>(null);


  useEffect(() => {
    const savedHistory = localStorage.getItem('queryHistory');
    if (savedHistory) {
      setQueryHistory(JSON.parse(savedHistory));
    }
  }, []);

  const saveQueryToHistory = (newQuery: string) => {
    const updatedHistory = [newQuery, ...queryHistory.filter(q => q !== newQuery)].slice(0, 1000);
    setQueryHistory(updatedHistory);
    localStorage.setItem('queryHistory', JSON.stringify(updatedHistory));
  };

  const handleSubmit = (e: React.FormEvent, seconds = 0) => {
    e.preventDefault();
    if ((isLoading || refreshing) && !seconds) return;
    const field = textareaRef.current;
    const selectedText = field && field.value.slice(field.selectionStart, field.selectionEnd) || null;
    if (!runbook) saveQueryToHistory(query);
    onSubmit(query, selectedText, seconds);
  };

  const prefix = editorText.slice(0, cursorPosition);
  const word = prefix.match(/\w+(?:\[[\d*]*\]?)?$/)?.[0] ?? '';
  const previewIndex = Math.max(0, selectedSuggestionIndex);
  const active = suggestions[previewIndex];
  const caretRef = useRef<HTMLSpanElement>(null);
  const selectedRef = useRef<HTMLButtonElement>(null);
  const pendingCursor = useRef<number | null>(null);

  useLayoutEffect(() => {
    setSuggestions([]);
    setSelectedSuggestionIndex(-1);
    if (!isFocused || cursorPosition < 1 || /\s$/.test(prefix)) return;
    // Don't complete a selection or insert a duplicate suffix inside a word.
    if (/[\w.\[]/.test(editorText[cursorPosition] ?? '')) return;
    let cancelled = false;
    const timer = setTimeout(async () => {
      try {
        const matches = await fetchAutocompleteSuggestions(editorText, cursorPosition);
        if (cancelled) return;
        const upper = /(?:^|\s)[A-Z]+$/.test(prefix);
        setSuggestions(upper ? matches.map(s => s.toUpperCase()) : matches);
      } catch (error) {
        if (!cancelled) console.error('Failed to fetch suggestions:', error);
      }
    }, 120);
    return () => { cancelled = true; clearTimeout(timer); };
  }, [editorText, cursorPosition, prefix, isFocused]);

  // Measure with the same wrapping, font and tabs as the textarea.
  useLayoutEffect(() => {
    const field = textareaRef.current;
    const caret = caretRef.current;
    if (!field || !caret) return;
    const place = () => {
      const top = caret.offsetTop - field.scrollTop;
      if (field.clientHeight && (top < 0 || top >= field.clientHeight)) {
        setSuggestions([]);
        return;
      }
      setSuggestionsPosition({ top, left: caret.offsetLeft - field.scrollLeft });
    };
    place();
    field.addEventListener('scroll', place);
    const observer = typeof ResizeObserver !== 'undefined' && new ResizeObserver(place);
    if (observer) observer.observe(field);
    return () => {
      field.removeEventListener('scroll', place);
      if (observer) observer.disconnect();
    };
  }, [suggestions]);

  useLayoutEffect(() => {
    selectedRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [selectedSuggestionIndex]);

  useLayoutEffect(() => {
    if (pendingCursor.current !== null) {
      textareaRef.current?.setSelectionRange(pendingCursor.current, pendingCursor.current);
      pendingCursor.current = null;
    }
  }, [query]);

  const insertSuggestion = (suffix: string) => {
    const next = cursorPosition + suffix.length;
    pendingCursor.current = next;
    setQuery(prefix + suffix + editorText.slice(cursorPosition));
    setCursorPosition(next);
    setSuggestions([]);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.nativeEvent.isComposing) return;
    if (e.key === 'Enter' && e.shiftKey) {
      handleSubmit(e);
    } else if (active && !e.shiftKey) {
      if (e.key === 'Tab' || (e.key === 'Enter' && selectedSuggestionIndex >= 0)) {
        insertSuggestion(active);
      } else if (e.key === 'ArrowDown') {
        setSelectedSuggestionIndex(Math.min(previewIndex + 1, suggestions.length - 1));
      } else if (e.key === 'ArrowUp') {
        setSelectedSuggestionIndex(Math.max(selectedSuggestionIndex - 1, 0));
      } else if (e.key === 'Escape') {
        setSuggestions([]);
      } else return;
      e.preventDefault();
    }
  };

  const handleCursorChange = (e: React.SyntheticEvent<HTMLTextAreaElement>) => {
    const { selectionStart, selectionEnd } = e.currentTarget;
    setCursorPosition(selectionStart === selectionEnd ? selectionStart : -1);
  };

  const fetchContextInfo = useCallback(async () => {
    try {
      const response = await fetch('/api/context');
      if (!response.ok) {
        throw new Error('Failed to fetch context info');
      }
      const data = await response.json();
      setContextInfo(data);
      onNamespaceChange?.(data.namespace);
      if (data.trace) onTrace?.(data.trace);
    } catch (error) {
      console.error('Failed to fetch context info:', error);
    }
  }, [onTrace, onNamespaceChange]);

  const fetchDryRunState = useCallback(async () => {
    try {
      // Use the new config endpoint
      const response = await fetch('/api/config');
      if (!response.ok) {
        throw new Error('Failed to fetch configuration');
      }
      const data = await response.json();
      setIsDryRunMode(data.dryRun);
    } catch (error) {
      console.error('Failed to fetch configuration:', error);
    }
  }, []);

  useEffect(() => {
    fetchContextInfo();
    fetchDryRunState(); // Fetch the initial configuration
  }, [fetchContextInfo, fetchDryRunState]);

  const toggleDryRunMode = (e: React.MouseEvent) => {
    // Prevent the button from submitting the form
    e.preventDefault();
    e.stopPropagation();

    // Use the new config endpoint with the updated value
    fetch('/api/config', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        dryRun: !isDryRunMode,
      }),
    })
      .then(response => response.json())
      .then(data => {
        setIsDryRunMode(data.dryRun);
      })
      .catch(error => {
        console.error('Error updating configuration:', error);
      });
  };

  const fetchNamespaces = useCallback(async () => {
    try {
      const response = await fetch('/api/namespaces');
      if (!response.ok) {
        throw new Error('Failed to fetch namespaces');
      }
      const data = await response.json();
      setNamespaces(data.namespaces || []);
    } catch (error) {
      console.error('Failed to fetch namespaces:', error);
    }
  }, []);

  const handleNamespaceSelect = (namespace: string) => {
    onStop?.();
    fetch('/api/namespace', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ namespace }),
    })
      .then(response => response.json())
      .then(data => {
        onNamespaceChange?.(data.namespace);
        if (contextInfo) {
          setContextInfo({
            ...contextInfo,
            namespace: data.namespace,
          });
        }
        setIsNamespaceSelectorOpen(false);
      })
      .catch(error => {
        console.error('Error setting namespace:', error);
      });
  };

  useEffect(() => {
    const close = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!namespaceSelectorRef.current?.contains(target)) setIsNamespaceSelectorOpen(false);
      if (intervalMenu.current && !intervalMenu.current.contains(target)) intervalMenu.current.open = false;
    };
    document.addEventListener('pointerdown', close);
    return () => document.removeEventListener('pointerdown', close);
  }, []);

  function closeIntervals() {
    intervalMenu.current!.open = false;
    intervalMenu.current!.querySelector('summary')?.focus();
  }

  const trace = contextInfo?.trace;
  const readOnly = contextInfo?.offline || trace || runbook;

  return (
    <>
      <header className="workspace-bar">
        <h1>Cyphernetes</h1>
        {contextInfo && (
          <div className="cluster-info">
            <span className="context-name" title={contextInfo.context}>{contextInfo.context}</span>
            <span aria-hidden="true">/</span>
            <div className="namespace-picker" ref={namespaceSelectorRef}>
              <button type="button" className="tool-button" title="Change namespace" aria-expanded={isNamespaceSelectorOpen}
                onClick={() => {
                  if (!isNamespaceSelectorOpen) fetchNamespaces();
                  setNamespaceFilter('');
                  setIsNamespaceSelectorOpen(!isNamespaceSelectorOpen);
                }}>
                <span>{contextInfo.namespace || 'All namespaces'}</span>
                <svg width="12" height="12" viewBox="0 0 12 12"><path d="m2 4 4 4 4-4" stroke="currentColor" fill="none" strokeWidth="1.5"/></svg>
              </button>
              {isNamespaceSelectorOpen && (
                <div className="namespace-selector" onKeyDown={e => { if (e.key === 'Escape') setIsNamespaceSelectorOpen(false); }}>
                  <input autoFocus type="search" placeholder="Search namespaces" value={namespaceFilter}
                    onChange={e => setNamespaceFilter(e.target.value)} />
                  {['', ...namespaces].filter(ns => (ns || 'All namespaces').toLowerCase().includes(namespaceFilter.toLowerCase())).map(ns => (
                    <button key={ns} type="button" aria-pressed={contextInfo.namespace === ns}
                      onClick={() => handleNamespaceSelect(ns)}>{ns || 'All namespaces'}</button>
                  ))}
                </div>
              )}
            </div>
            {readOnly ? <span className="read-only">Read only</span> : (
              <button type="button" className="tool-button dry-run" aria-pressed={isDryRunMode}
                onClick={toggleDryRunMode}>Dry run {isDryRunMode ? 'on' : 'off'}</button>
            )}
          </div>
        )}
        <div className="editor-tools">
          <Runbooks query={query} onLoad={text => onChange?.(text, true)} />
          <button type="button" className="tool-button" title="Query history (⌘/Ctrl K)" aria-label="History" onClick={() => setIsHistoryModalOpen(true)}>
            <svg width="17" height="17" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round">
              <path d="M2 4v4h4M2.5 8a7.5 7.5 0 1 1 1 6M10 6v4l3 2"/>
            </svg>
            <span>History</span>
          </button>
          {themePicker}
        </div>
      </header>
      <form className="query-form" onSubmit={handleSubmit}>
        <div className="panel-head">
          <h2>Query</h2>
          {trace && <button type="button" className="tool-button trace-link" onClick={() => onTrace?.(trace)}>Trace {trace}</button>}
          {runbook && <button type="button" className="tool-button" onClick={() => onChange?.('', false)}>New query</button>}
          {!isPanelOpen && <button className="tool-button" type="button" onClick={onShowResults}>Show results</button>}
          <span className="query-status" role="status">
            {refreshing ? `Refreshing every ${intervalLabel(interval)}` : queryStatus && (
              <span className={queryStatus.status}>
                {queryStatus.numQueries} {queryStatus.numQueries === 1 ? 'query' : 'queries'} {queryStatus.status} in {queryStatus.time.toFixed(2)}s
              </span>
            )}
          </span>
          <div className="run-controls">
            {refreshing ? (
              <button key="stop" type="button" className="submit-button" onClick={onStop}>
                <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><rect x="1" y="1" width="10" height="10" rx="1" fill="currentColor"/></svg>
                Stop refreshing
              </button>
            ) : (
              <button type="submit" className="submit-button" disabled={isLoading || !query.trim()} title="Run selection or query (Shift+Enter)">
                <svg width="13" height="13" viewBox="0 0 14 14"><path d="M3 1 13 7 3 13Z" fill="currentColor"/></svg>
                {isLoading ? 'Executing...' : 'Run query'}
              </button>
            )}
            {contextInfo && !contextInfo.offline && (
              <details ref={intervalMenu} onKeyDown={e => { if (e.key === 'Escape') closeIntervals(); }}>
                <summary className="submit-button" title="Auto-refresh a read query" aria-label={`Auto-refresh interval, ${intervalLabel(interval)}`}>
                  <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true">
                    <path d="M13.5 7a5.6 5.6 0 1 0-1.2 4.6M10 7h3.5V3.5"/>
                  </svg>
                  {intervalLabel(interval)}
                  <svg width="11" height="11" viewBox="0 0 12 12" aria-hidden="true"><path d="m2 4 4 4 4-4" stroke="currentColor" fill="none" strokeWidth="1.5"/></svg>
                </summary>
                <div className="picker-list" role="group" aria-label="Auto-refresh">
                  <strong>Auto-refresh</strong>
                  {[2, 5, 10, 30, 60].map(seconds => (
                    <button key={seconds} type="button" aria-pressed={!!refreshing && seconds === interval}
                      disabled={!query.trim() || (isLoading && !refreshing)}
                      onClick={e => { closeIntervals(); setIntervalSeconds(seconds); handleSubmit(e, seconds); }}>
                      {seconds === 60 ? '1 minute' : seconds + ' seconds'}
                    </button>
                  ))}
                </div>
              </details>
            )}
          </div>
        </div>
        <div className="query-editor">
          <SyntaxHighlighter language={CYPHER_LANGUAGE} useInlineStyles={false} wrapLines wrapLongLines
            lineProps={() => ({})} aria-hidden="true">
            {editorText}
          </SyntaxHighlighter>
          <textarea
            ref={textareaRef}
            value={query}
            aria-label="Cyphernetes query"
            aria-autocomplete="both"
            aria-controls={active ? 'query-suggestions' : undefined}
            aria-activedescendant={active ? `suggestion-${previewIndex}` : undefined}
            onChange={e => { setQuery(e.target.value); handleCursorChange(e); }}
            onKeyDown={handleKeyDown}
            onSelect={handleCursorChange}
            onScroll={event => {
              const pre = event.currentTarget.previousElementSibling;
              if (pre) pre.scrollTop = event.currentTarget.scrollTop;
            }}
            onFocus={e => { setIsFocused(true); handleCursorChange(e); }}
            onBlur={() => setIsFocused(false)}
            placeholder="Your Cyphernetes query here..."
            disabled={isLoading}
            className="query-textarea"
            spellCheck="false"
          />
          {active && (
            <>
              <div className="completion-mirror" aria-hidden="true">{prefix}<span ref={caretRef} /></div>
              {(!editorText[cursorPosition] || editorText[cursorPosition] === '\n') && (
                <span className="completion-preview" aria-hidden="true" style={suggestionsPosition}>{active}</span>
              )}
              <div id="query-suggestions" className="suggestions" role="listbox" aria-label="Completions"
                style={{
                  top: `calc(${suggestionsPosition.top}px + 1lh)`,
                  left: `clamp(4px, ${suggestionsPosition.left}px - ${word.length}ch - 12px, 100% - var(--menu-width) - 4px)`,
                }}>
                {suggestions.map((suggestion, index) => {
                  const selected = index === previewIndex;
                  return (
                    <button key={suggestion} type="button" role="option" id={`suggestion-${index}`}
                      ref={selected ? selectedRef : null} aria-selected={selected} tabIndex={-1}
                      onMouseDown={e => e.preventDefault()} onClick={() => insertSuggestion(suggestion)}>
                      <span><strong>{word}</strong>{suggestion.replace(/\.$/, '')}</span>
                      {selected && <kbd aria-hidden="true">Tab</kbd>}
                    </button>
                  );
                })}
              </div>
            </>
          )}
        </div>
        <div className="editor-foot">
          {query.trim() ? <span>Shift + Enter to run selection or query</span> : (
            <button type="button" onClick={() => setQuery('MATCH (s:Service)\nOPTIONAL MATCH (s)->(p:Pod)\nRETURN s.metadata.name, p.metadata.name')}>
              Try a Service to Pod query
            </button>
          )}
          <span>{query.split('\n').length} {query.includes('\n') ? 'lines' : 'line'}</span>
        </div>
      </form>
      <HistoryModal
        isOpen={isHistoryModalOpen}
        onClose={() => setIsHistoryModalOpen(false)}
        history={queryHistory}
        onSelectQuery={(selectedQuery) => {
          if (onChange) onChange(selectedQuery, false);
          else setQuery(selectedQuery);
          setCursorPosition(selectedQuery.length);
        }}
      />
    </>
  );
};

export default QueryInput;
