import React, { useEffect, useRef, useState } from 'react';
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter';
import cyphernetes, { CYPHER_LANGUAGE } from '../utils/cypherHighlight';
import './HistoryModal.css';

SyntaxHighlighter.registerLanguage(CYPHER_LANGUAGE, cyphernetes);

// The highlighter mutates each line's props when it adds token classes.
const QueryPreview = React.memo(({ query }: { query: string }) => (
  <SyntaxHighlighter language={CYPHER_LANGUAGE} useInlineStyles={false} wrapLongLines lineProps={() => ({})}>
    {query}
  </SyntaxHighlighter>
));

interface HistoryModalProps {
  isOpen: boolean;
  onClose: () => void;
  history: string[];
  onSelectQuery: (query: string) => void;
}

export default function HistoryModal({ isOpen, onClose, history, onSelectQuery }: HistoryModalProps) {
  const [search, setSearch] = useState('');
  const [index, setIndex] = useState(0);
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const selected = useRef<HTMLLIElement>(null);

  useEffect(() => {
    const modal = dialog.current;
    if (!modal) return;
    const previous = document.activeElement as HTMLElement;
    setSearch('');
    setIndex(0);
    if (modal.showModal) modal.showModal();
    else modal.open = true;
    input.current?.focus();
    return () => {
      modal.close?.();
      previous?.focus();
    };
  }, [isOpen]);

  useEffect(() => {
    selected.current?.scrollIntoView?.({ block: 'nearest' });
  }, [index, search, isOpen]);

  if (!isOpen) return null;
  const term = search.toLowerCase();
  const matches = history.filter(query => query.toLowerCase().includes(term));

  function choose(query: string) {
    onSelectQuery(query);
    onClose();
  }

  function navigate(e: React.KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const next = index + (e.key === 'ArrowDown' ? 1 : -1);
      if (next >= 0 && next < matches.length) setIndex(next);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (matches[index]) choose(matches[index]);
    }
  }

  return (
    <dialog ref={dialog} className="history-modal" aria-label="Query history" onCancel={onClose}
      onClick={e => { if (e.target === e.currentTarget) onClose(); }}
      onKeyDown={e => { if (e.key === 'Escape') { e.preventDefault(); onClose(); } }}>
      <header>
        <h2>Query history</h2>
        <button type="button" aria-label="Close history" onClick={onClose}>
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M3.5 3.5l9 9m0-9-9 9" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
          </svg>
        </button>
      </header>
      <div className="history-search">
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" aria-hidden="true">
          <circle cx="6.75" cy="6.75" r="4.75" />
          <path d="M10.25 10.25 14 14" strokeLinecap="round" />
        </svg>
        <input ref={input} role="combobox" aria-label="Search history" placeholder="Search history"
          aria-controls="history-list" aria-expanded={matches.length > 0}
          aria-activedescendant={matches.length ? `history-${index}` : undefined}
          value={search} onChange={e => { setSearch(e.target.value); setIndex(0); }}
          onKeyDown={navigate} />
        <span aria-live="polite">{matches.length} {matches.length === 1 ? 'query' : 'queries'}</span>
      </div>
      <ul id="history-list" className="history-list" role="listbox" aria-label="Past queries">
        {matches.map((query, i) => (
          <li key={query} id={`history-${i}`} role="option" aria-selected={i === index}
            ref={i === index ? selected : null} onClick={() => choose(query)}>
            <QueryPreview query={query} />
          </li>
        ))}
      </ul>
      {!matches.length && (
        <p role="status">{history.length ? 'No matches. Try a resource name or a different keyword.' : 'Queries you run in this browser will appear here.'}</p>
      )}
      <footer>
        {matches.length > 0 && <>
          <span><kbd>↑</kbd><kbd>↓</kbd> Select</span>
          <span><kbd>Enter</kbd> Load query</span>
        </>}
        <span><kbd>Esc</kbd> Close</span>
      </footer>
    </dialog>
  );
}
