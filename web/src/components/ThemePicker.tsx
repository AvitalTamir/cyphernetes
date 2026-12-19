import { useEffect, useRef } from 'react';

const themes = ['Light', 'Dark', 'Forest', 'Desert', 'Ocean', 'Autumn'];
const key = 'cyphernetes.theme';

export function savedTheme() {
  try {
    const saved = localStorage.getItem(key);
    if (saved && themes.includes(saved)) return saved;
  } catch { /* Storage is optional. */ }
  return 'Light';
}

export default function ThemePicker({ theme, onChange }: { theme: string; onChange: (name: string) => void }) {
  const menu = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    document.documentElement.dataset.theme = theme.toLowerCase();
    try { localStorage.setItem(key, theme); } catch { /* Keep the in-memory selection. */ }
  }, [theme]);

  useEffect(() => {
    const close = (e: PointerEvent) => {
      if (menu.current && !menu.current.contains(e.target as Node)) menu.current.open = false;
    };
    document.addEventListener('pointerdown', close);
    return () => document.removeEventListener('pointerdown', close);
  }, []);

  function close() {
    menu.current!.open = false;
    menu.current!.querySelector('summary')?.focus();
  }

  return (
    <details className="theme-picker" ref={menu} onKeyDown={e => { if (e.key === 'Escape') close(); }}>
      <summary className="tool-button" aria-label={`Theme, ${theme}`} title="Change theme">
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7">
          <circle cx="12" cy="12" r="9" /><path d="M12 3a9 9 0 0 1 0 18Z" fill="currentColor" />
        </svg>
        <span>{theme}</span>
      </summary>
      <div className="picker-list" role="group" aria-label="Theme">
        {themes.map(name => (
          <button key={name} type="button" aria-pressed={theme === name} onClick={() => { onChange(name); close(); }}>
            <span className="swatch" data-theme={name.toLowerCase()} />{name}
          </button>
        ))}
      </div>
    </details>
  );
}
