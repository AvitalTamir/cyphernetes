import React, { useState, useRef, KeyboardEvent, useEffect, useCallback } from 'react';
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
  onSubmit: (query: string, selectedText: string | null) => void;
  value?: string;
  onChange?: (value: string, runbook?: boolean) => void;
  onTrace?: (target: string) => void;
  onStop?: () => void;
  watching?: boolean;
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

const QueryInput: React.FC<QueryInputProps> = ({
  onSubmit,
  isLoading,
  queryStatus,
  isHistoryModalOpen,
  setIsHistoryModalOpen,
  isPanelOpen, onShowResults, themePicker, value, onChange, onTrace, onStop, watching, runbook
}) => {
  const [localQuery, setLocalQuery] = useState('');
  const query = value ?? localQuery;
  const setQuery = onChange ?? setLocalQuery;
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [cursorPosition, setCursorPosition] = useState(0);
  const [selectedSuggestionIndex, setSelectedSuggestionIndex] = useState(-1);
  const [isFocused, setIsFocused] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const [suggestionsPosition, setSuggestionsPosition] = useState({ top: 0, left: 0 });

  const [queryHistory, setQueryHistory] = useState<string[]>([]);

  const [contextInfo, setContextInfo] = useState<ContextInfo | null>(null);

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

  useEffect(() => {
    const lines = query.slice(0, cursorPosition).split('\n');
    setSuggestionsPosition({
      top: lines.length * 23 + 16 - (textareaRef.current?.scrollTop ?? 0),
      left: lines[lines.length - 1].length * 8.4 + 48,
    });
  }, [cursorPosition, query]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (isLoading || watching) return;
    const field = textareaRef.current;
    const selectedText = field && field.value.slice(field.selectionStart, field.selectionEnd) || null;
    if (!runbook) saveQueryToHistory(query);
    onSubmit(query, selectedText);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && e.shiftKey) {
      e.preventDefault();
      handleSubmit(e);
    } else if (e.key === 'Tab' && suggestions.length > 0) {
      e.preventDefault();
      if (suggestions.length > 0) {
        insertSuggestion(suggestions[selectedSuggestionIndex !== -1 ? selectedSuggestionIndex : 0]);
      }
    } else if (e.key === 'ArrowDown' && suggestions.length > 0) {
      e.preventDefault();
      setSelectedSuggestionIndex((prevIndex) =>
        prevIndex < suggestions.length - 1 ? prevIndex + 1 : prevIndex
      );
      scrollSuggestionIntoView(selectedSuggestionIndex + 1);
    } else if (e.key === 'ArrowUp' && suggestions.length > 0) {
      e.preventDefault();
      setSelectedSuggestionIndex((prevIndex) => (prevIndex > 0 ? prevIndex - 1 : 0));
      scrollSuggestionIntoView(selectedSuggestionIndex - 1);
    } else if (e.key === 'Enter' && selectedSuggestionIndex !== -1) {
      e.preventDefault();
      insertSuggestion(suggestions[selectedSuggestionIndex]);
    }
  };

  const scrollSuggestionIntoView = (index: number) => {
    if (suggestionsRef.current) {
      const suggestionItems = suggestionsRef.current.getElementsByClassName('suggestion-item');
      if (suggestionItems[index]) {
        suggestionItems[index].scrollIntoView({
          behavior: 'smooth',
          block: 'nearest',
        });
      }
    }
  };

  const insertSuggestion = (suggestion: string) => {
    const newQuery = query.slice(0, cursorPosition) + suggestion + query.slice(cursorPosition);
    const newCursorPosition = cursorPosition + suggestion.length;

    setQuery(newQuery);
    setCursorPosition(newCursorPosition);
    setSuggestions([]);
    setSelectedSuggestionIndex(-1);

    // Update the cursor position in the textarea
    if (textareaRef.current) {
      textareaRef.current.setSelectionRange(newCursorPosition, newCursorPosition);
    }
};

  const debouncedFetchSuggestions = useCallback(
    debounce(async (query: string, position: number) => {
      try {
        const fetchedSuggestions = await fetchAutocompleteSuggestions(query, position);
        // Ensure suggestions are unique
        const uniqueSuggestions = Array.from(new Set(fetchedSuggestions));
        setSuggestions(uniqueSuggestions);
        setSelectedSuggestionIndex(-1);
      } catch (error) {
        console.error('Failed to fetch suggestions:', error);
      }
    }, 300),
    []
  );

  useEffect(() => {
    if (isFocused && query.trim()) debouncedFetchSuggestions(query, cursorPosition);
    else setSuggestions([]);
  }, [query, cursorPosition, isFocused, debouncedFetchSuggestions]);

  const handleQueryChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const newQuery = e.target.value;
    const newPosition = e.target.selectionStart;
    setQuery(newQuery);
    setCursorPosition(newPosition);
  };

  const handleCursorChange = (e: React.SyntheticEvent<HTMLTextAreaElement>) => {
    const newPosition = e.currentTarget.selectionStart;
    setCursorPosition(newPosition);
  };

  const isEndOfLine = () => {
    if (textareaRef.current) {
      const lines = query.split('\n');
      const currentLineIndex = query.substr(0, cursorPosition).split('\n').length - 1;
      const currentLine = lines[currentLineIndex];
      return cursorPosition === query.length ||
             (currentLineIndex < lines.length - 1 &&
              cursorPosition === query.indexOf('\n', query.indexOf(currentLine)) - 1);
    }
    return false;
  };

  const suggestionsRef = useRef<HTMLDivElement>(null);

  const handleSuggestionClick = (e: React.MouseEvent, suggestion: string) => {
    e.preventDefault();
    e.stopPropagation();
    insertSuggestion(suggestion);
    if (textareaRef.current) {
      textareaRef.current.focus();
    }
  };

  const fetchContextInfo = useCallback(async () => {
    try {
      const response = await fetch('/api/context');
      if (!response.ok) {
        throw new Error('Failed to fetch context info');
      }
      const data = await response.json();
      setContextInfo(data);
      if (data.trace) onTrace?.(data.trace);
    } catch (error) {
      console.error('Failed to fetch context info:', error);
    }
  }, [onTrace]);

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
        // Update the context info with the new namespace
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

  // Close namespace selector when clicking outside
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (
        namespaceSelectorRef.current &&
        !namespaceSelectorRef.current.contains(event.target as Node)
      ) {
        setIsNamespaceSelectorOpen(false);
      }
    };

    if (isNamespaceSelectorOpen) {
      document.addEventListener('mousedown', handleClickOutside);
    }

    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
    };
  }, [isNamespaceSelectorOpen]);

  const trace = contextInfo?.trace;
  const readOnly = contextInfo?.offline || trace || runbook;

  return (
    <>
      <header className="workspace-bar">
        <h1>
          <svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true">
            <path d="M16 0 29.86 8v16L16 32 2.14 24V8Z" fill="var(--accent)"/>
            <g stroke="var(--on-accent)" strokeWidth="2" fill="var(--accent)">
              <path d="M22.3 12.5 16 8.8l-6.3 3.7v7L16 23.2l5.1-3" fill="none"/>
              <circle cx="16" cy="8.8" r="2.4"/>
              <circle cx="16" cy="23.2" r="2.4"/>
            </g>
            <path fill="var(--on-accent)" d="M24.8 17.9 18.6 17.9 21.7 23.3Z"/>
          </svg>
          Cyphernetes
        </h1>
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
            {watching ? 'Watching every 2s' : queryStatus && (
              <span className={queryStatus.status}>
                {queryStatus.numQueries} {queryStatus.numQueries === 1 ? 'query' : 'queries'} {queryStatus.status} in {queryStatus.time.toFixed(2)}s
              </span>
            )}
          </span>
          {watching ? (
            <button type="button" className="submit-button" onClick={onStop}>Stop watching</button>
          ) : (
            <button type="submit" className="submit-button" disabled={isLoading || !query.trim()} title="Run selection or query (Shift+Enter)">
              <svg width="13" height="13" viewBox="0 0 14 14"><path d="M3 1 13 7 3 13Z" fill="currentColor"/></svg>
              {isLoading ? 'Executing...' : 'Run query'}
            </button>
          )}
        </div>
        <div className="query-editor">
          <SyntaxHighlighter language={CYPHER_LANGUAGE} useInlineStyles={false} wrapLines wrapLongLines
            lineProps={() => ({})} aria-hidden="true">
            {query}
          </SyntaxHighlighter>
          <textarea
            ref={textareaRef}
            value={query}
            aria-label="Cyphernetes query"
            onChange={handleQueryChange}
            onKeyDown={handleKeyDown}
            onSelect={handleCursorChange}
            onScroll={event => {
              const pre = event.currentTarget.previousElementSibling;
              if (pre) pre.scrollTop = event.currentTarget.scrollTop;
            }}
            onFocus={() => setIsFocused(true)}
            onBlur={() => setIsFocused(false)}
            placeholder="Your Cyphernetes query here..."
            disabled={isLoading}
            className="query-textarea"
            spellCheck="false"
          />
          {isFocused && isEndOfLine() && suggestions.length > 0 && suggestions[0] !== '' && (
            <div ref={suggestionsRef} className="suggestions" style={{...suggestionsPosition, left: `min(${suggestionsPosition.left}px, 100% - 260px)`}}>
              {suggestions.map((suggestion, index) => (
                <button type="button" key={suggestion} className={`suggestion-item ${index === selectedSuggestionIndex ? 'highlighted' : ''}`}
                  onClick={e => handleSuggestionClick(e, suggestion)} onMouseDown={e => e.preventDefault()}>
                  {suggestion}
                </button>
              ))}
            </div>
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

// Debounce function
function debounce<F extends (...args: any[]) => any>(func: F, wait: number): (...args: Parameters<F>) => void {
  let timeoutId: ReturnType<typeof setTimeout> | null = null;
  return (...args: Parameters<F>) => {
    if (timeoutId !== null) {
      clearTimeout(timeoutId);
    }
    timeoutId = setTimeout(() => func(...args), wait);
  };
}

export default QueryInput;
