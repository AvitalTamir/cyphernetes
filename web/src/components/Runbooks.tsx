import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import './Runbooks.css';

type Runbook = { name: string; query: string };
type Props = { query: string; onLoad: (query: string) => void };
const key = 'cyphernetes.runbooks';

export default function Runbooks({ query, onLoad }: Props) {
  const button = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDialogElement>(null);
  const file = useRef<HTMLInputElement>(null);
  const [anchor, setAnchor] = useState<DOMRect | null>(null);
  const [books, setBooks] = useState<Runbook[]>([]);
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const title = name.trim();
  const canSave = Boolean(title && query.trim());

  useEffect(() => {
    const dialog = panel.current;
    if (!dialog) return;
    if (dialog.showModal) dialog.showModal();
    else dialog.open = true;
    dialog.querySelector('input')?.focus();
    return () => dialog.close?.();
  }, [anchor]);

  function close() {
    panel.current?.close?.();
    setAnchor(null);
    button.current?.focus();
  }

  function open() {
    setAnchor(button.current!.getBoundingClientRect());
    setError('');
    try {
      const saved = JSON.parse(localStorage.getItem(key) || '[]');
      setBooks(saved.filter((b: Runbook) => typeof b?.name === 'string' && typeof b.query === 'string'));
    } catch {
      setBooks([]);
      setError('Could not read saved runbooks in this browser.');
    }
  }

  function update(next: Runbook[]) {
    try {
      localStorage.setItem(key, JSON.stringify(next));
      setBooks(next);
      setError('');
    } catch {
      setError('Could not save changes. Check browser storage or download a copy.');
    }
  }

  function save() {
    if (canSave) update([{ name: title, query }, ...books.filter(b => b.name !== title)]);
  }

  function load(book: Runbook) {
    setName(book.name);
    close();
    onLoad(book.query);
  }

  function importFile(selected: File) {
    if (!/\.cypher$/i.test(selected.name)) {
      setError('Choose a .cypher file.');
      return;
    }
    const reader = new FileReader();
    reader.onerror = () => setError('Could not read this file.');
    reader.onload = () => load({ name: selected.name.replace(/\.cypher$/i, ''), query: String(reader.result) });
    reader.readAsText(selected);
  }

  return (
    <>
      <button type="button" className="tool-button" ref={button} aria-haspopup="dialog" title="Runbooks" aria-label="Runbooks"
        aria-expanded={!!anchor} onClick={() => anchor ? close() : open()}>
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
          strokeWidth="1.4" strokeLinejoin="round" aria-hidden="true">
          <path d="M8 3.8C6.2 2.6 4 2.3 1.5 2.6v10C4 12.3 6.2 12.6 8 13.8c1.8-1.2 4-1.5 6.5-1.2v-10C12 2.3 9.8 2.6 8 3.8Zm0 0v10" />
        </svg>
        <span>Runbooks</span>
      </button>
      {anchor && createPortal(
        <dialog className="runbooks-panel" ref={panel} aria-label="Runbooks" onCancel={close}
          style={{
            top: anchor.bottom + 8,
            maxHeight: `calc(100dvh - ${anchor.bottom + 20}px)`,
            right: `clamp(12px, ${window.innerWidth - anchor.right}px, 100vw - 372px)`,
          }}
          onClick={e => { if (e.target === e.currentTarget) close(); }}
          onKeyDown={e => {
            e.stopPropagation();
            if (e.key === 'Escape') { e.preventDefault(); close(); }
          }}>
          <header>
            <h2>Runbooks</h2>
            <button type="button" className="runbooks-icon" aria-label="Close runbooks" onClick={close}>
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M3.5 3.5l9 9m0-9-9 9" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
              </svg>
            </button>
          </header>
          <div className="runbooks-entry">
            <input aria-label="Runbook name" placeholder="Runbook name" value={name}
              onChange={e => setName(e.target.value)}
              onKeyDown={e => { if (e.key === 'Enter') { e.preventDefault(); save(); } }} />
            <button type="button" className="runbooks-save" disabled={!canSave} onClick={save}>
              {books.some(b => b.name === title) ? 'Update' : 'Save'}
            </button>
          </div>
          {error && <p role="alert">{error}</p>}
          {books.length ? (
            <>
              <p>Saved in this browser</p>
              <ul aria-label="Saved runbooks">
                {books.map(book => (
                  <li key={book.name}>
                    <button type="button" className="runbooks-load" title={book.name}
                      onClick={() => load(book)}>
                      <span>{book.name}</span>
                      <code aria-hidden="true">{book.query.trim()}</code>
                    </button>
                    <button type="button" className="runbooks-icon runbooks-delete"
                      aria-label={`Delete ${book.name}`} title={`Delete ${book.name}`}
                      onClick={() => update(books.filter(b => b !== book))}>
                      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
                        strokeWidth="1.4" strokeLinejoin="round" strokeLinecap="round" aria-hidden="true">
                        <path d="M2 4h12M6 4V2h4v2M3.5 4l.8 10h7.4l.8-10M6.5 7v4m3-4v4" />
                      </svg>
                    </button>
                  </li>
                ))}
              </ul>
            </>
          ) : !error && (
            <p className="runbooks-empty" role="status">
              <strong>No saved runbooks</strong>
              {query.trim() ? 'Give your query a name to save it in this browser.' : 'Write a query or open a .cypher file to get started.'}
            </p>
          )}
          <footer>
            <input hidden ref={file} type="file" accept=".cypher" aria-label="Import .cypher file"
              onChange={e => {
                const selected = e.target.files?.[0];
                if (selected) importFile(selected);
                e.target.value = '';
              }} />
            <button type="button" onClick={() => file.current?.click()}>Open .cypher</button>
            {query.trim() && <a download={`${title.replace(/\.cypher$/i, '') || 'runbook'}.cypher`}
              href={`data:text/plain;charset=utf-8,${encodeURIComponent(query)}`}>Download .cypher</a>}
            <p>Use <code>//</code> for comments and <code>;</code> to separate queries.</p>
          </footer>
        </dialog>,
        document.body
      )}
    </>
  );
}
