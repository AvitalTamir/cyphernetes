import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import Runbooks from './Runbooks';

const text = '// Check traffic\nMATCH (s:Service) RETURN s;\nMATCH (p:Pod) RETURN p;\n';
const button = (name: string) => screen.getByRole('button', { name });
const open = () => fireEvent.click(button('Runbooks'));

afterEach(() => localStorage.clear());

it('saves, updates, reopens and deletes a named runbook without submitting the editor', () => {
  const load = vi.fn();
  const submit = vi.fn();
  const editor = (query: string) => <form onSubmit={submit}><Runbooks query={query} onLoad={load} /></form>;
  const view = render(editor('first'));
  open();
  const name = screen.getByRole('textbox', { name: 'Runbook name' });
  fireEvent.change(name, { target: { value: ' Shop ' } });
  fireEvent.keyDown(name, { key: 'Enter' });
  view.rerender(editor(text));
  fireEvent.click(button('Update'));
  expect(load).not.toHaveBeenCalled();
  view.unmount();

  render(editor(''));
  open();
  fireEvent.click(button('Shop'));
  expect(load).toHaveBeenCalledWith(text);
  expect(screen.queryByRole('dialog')).toBeNull();
  open();
  fireEvent.click(button('Delete Shop'));
  expect(screen.queryByRole('button', { name: 'Shop' })).toBeNull();
  expect(submit).not.toHaveBeenCalled();
});

it('imports and downloads the original plain text with comments and line breaks', async () => {
  const load = vi.fn();
  const view = render(<Runbooks query="" onLoad={load} />);
  open();
  const file = screen.getByLabelText('Import .cypher file');
  fireEvent.change(file, { target: { files: [new File([text], 'shop.txt')] } });
  expect(screen.getByRole('alert').textContent).toMatch(/\.cypher/);
  expect(load).not.toHaveBeenCalled();
  fireEvent.change(file, { target: { files: [new File([text], 'shop.cypher')] } });
  await waitFor(() => expect(load).toHaveBeenCalledWith(text));
  view.rerender(<Runbooks query={text} onLoad={load} />);
  open();
  const link = screen.getByRole('link', { name: 'Download .cypher' });
  expect(link.getAttribute('download')).toBe('shop.cypher');
  expect(link.getAttribute('href')).toBe('data:text/plain;charset=utf-8,' + encodeURIComponent(text));
});

it('keeps the editor usable when local storage is malformed', () => {
  localStorage.setItem('cyphernetes.runbooks', 'invalid');
  render(<Runbooks query="" onLoad={vi.fn()} />);
  open();
  expect(screen.getByRole('alert').textContent).toMatch(/saved runbooks/);
  expect(button('Save')).toBeDisabled();
  fireEvent.keyDown(screen.getByRole('textbox'), { key: 'Escape' });
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(document.activeElement).toBe(button('Runbooks'));
});
