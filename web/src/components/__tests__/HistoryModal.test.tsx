import { fireEvent, render, screen } from '@testing-library/react';
import { describe, test, expect, vi } from 'vitest';
import HistoryModal from '../HistoryModal';

describe('HistoryModal', () => {
  const history = ['MATCH (s:Service) RETURN s', 'MATCH (p:Pod) RETURN p'];
  const props = { isOpen: true, history, onSelectQuery: vi.fn(), onClose: vi.fn() };

  test('uses the editor grammar for multi-line comments and query keywords', () => {
    const { container } = render(<HistoryModal {...props} history={['/*\n multi line\n*/\nMATCH (n) RETURN n']} />);
    const comments = Array.from(container.querySelectorAll('.token.comment'), token => token.textContent);
    expect(comments.join('')).toMatch(/\/\*\s*multi line\s*\*\//);
    expect(container.querySelector('.token.keyword')).toHaveTextContent('MATCH');
  });

  test('searches and loads a query with the keyboard', () => {
    render(<HistoryModal {...props} />);
    const input = screen.getByRole('combobox', { name: 'Search history' });
    expect(input).toHaveFocus();
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(screen.getAllByRole('option')[1]).toHaveAttribute('aria-selected', 'true');
    fireEvent.change(input, { target: { value: 'service' } });
    expect(screen.getAllByRole('option')).toHaveLength(1);
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(props.onSelectQuery).toHaveBeenCalledWith(history[0]);
    expect(props.onClose).toHaveBeenCalledTimes(1);
  });

  test('distinguishes an empty history from an empty search and closes on Escape', () => {
    const view = render(<HistoryModal {...props} history={[]} />);
    expect(screen.getByRole('status')).toHaveTextContent('Queries you run');
    view.rerender(<HistoryModal {...props} />);
    const input = screen.getByRole('combobox');
    fireEvent.change(input, { target: { value: 'deployment' } });
    expect(screen.getByRole('status')).toHaveTextContent('No matches');
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(props.onSelectQuery).not.toHaveBeenCalled();
    fireEvent.keyDown(input, { key: 'Escape' });
    expect(props.onClose).toHaveBeenCalledTimes(1);
  });

  test('renders nothing when closed', () => {
    const { container } = render(<HistoryModal {...props} isOpen={false} />);
    expect(container.firstChild).toBeNull();
  });
});
