import React from 'react';
import { flushSync } from 'react-dom';
import { render, fireEvent, screen, waitFor, act } from '@testing-library/react';
import { expect, test, describe, vi, beforeEach } from 'vitest';
import QueryInput from '../QueryInput';
import { fetchAutocompleteSuggestions } from '../../api/queryApi';

// Mock fetch globally
const mockFetch = vi.fn();
globalThis.fetch = mockFetch as unknown as typeof fetch;

describe('QueryInput Component', () => {
  beforeEach(() => {
    // Reset all mocks before each test
    vi.clearAllMocks();
    
    // Setup default mock for context API
    mockFetch.mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ context: 'test-context', namespace: 'test-namespace' })
    });
  });

  test('completes the original kind and field at the cursor in one request', async () => {
    const prefix = 'MATCH (p:Pod) RETURN p.status.';
    await fetchAutocompleteSuggestions(prefix + 'phase', prefix.length);
    expect(mockFetch).toHaveBeenCalledTimes(1);
    expect(mockFetch).toHaveBeenCalledWith(`/api/autocomplete?query=${encodeURIComponent(prefix)}&position=${prefix.length}`);
  });

  test('previews the missing suffix and accepts a field without moving past the next line', async () => {
    render(<QueryInput onSubmit={vi.fn()} isLoading={false} queryStatus={null}
      isHistoryModalOpen={false} setIsHistoryModalOpen={() => {}} isPanelOpen />);
    const field = screen.getByRole('textbox') as HTMLTextAreaElement;
    const prefix = 'MATCH (p:Pod) RETURN p.s';
    const tail = '\n// next line';
    mockFetch.mockResolvedValueOnce({ ok: true, json: async () => ({ suggestions: ['pec.', 'tatus.'] }) });
    fireEvent.focus(field);
    fireEvent.change(field, { target: { value: prefix + tail, selectionStart: prefix.length, selectionEnd: prefix.length } });

    expect((await screen.findAllByRole('option')).map(o => o.querySelector('span')?.textContent)).toEqual(['spec', 'status']);
    expect(screen.getByText('pec.', { selector: '.completion-preview' })).toBeInTheDocument();
    expect(field.value).toBe(prefix + tail);
    fireEvent.keyDown(field, { key: 'ArrowDown' });
    expect(screen.getByText('tatus.')).toBeInTheDocument();
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(field.value).toBe(prefix + 'tatus.' + tail);
    expect(field.selectionStart).toBe(prefix.length + 'tatus.'.length);
  });

  test('ignores late replies and lets Escape dismiss a completion before Tab', async () => {
    render(<QueryInput onSubmit={vi.fn()} isLoading={false} queryStatus={null}
      isHistoryModalOpen={false} setIsHistoryModalOpen={() => {}} isPanelOpen />);
    const field = screen.getByRole('textbox');
    let resolve!: (value: unknown) => void;
    const slow = new Promise(done => { resolve = done; });
    mockFetch.mockResolvedValueOnce({ ok: true, json: () => slow })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ suggestions: ['etadata.'] }) });
    fireEvent.focus(field);
    const prefix = 'MATCH (p:Pod) RETURN p.';
    fireEvent.change(field, { target: { value: prefix } });
    await waitFor(() => expect(mockFetch).toHaveBeenCalledWith(expect.stringContaining('/api/autocomplete?')));
    fireEvent.change(field, { target: { value: prefix + 'm' } });
    await screen.findByRole('listbox');
    await act(async () => resolve({ suggestions: ['apiVersion'] }));
    expect(screen.getByText('etadata.')).toBeInTheDocument();
    fireEvent.keyDown(field, { key: 'Escape' });
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(fireEvent.keyDown(field, { key: 'Tab' })).toBe(true);
    expect(field).toHaveValue(prefix + 'm');
  });

  test('refresh uses the selection and stopping does not submit the form', async () => {
    const onSubmit = vi.fn();
    function Editor() {
      const [refreshing, setRefreshing] = React.useState(false);
      return <QueryInput value="MATCH (p:Pod) RETURN p; MATCH (s:Service) RETURN s" refreshing={refreshing}
        onStop={() => flushSync(() => setRefreshing(false))} isLoading={false}
        onSubmit={(...args) => { onSubmit(...args); setRefreshing(true); }}
        queryStatus={null} isHistoryModalOpen={false} setIsHistoryModalOpen={() => {}} isPanelOpen />;
    }
    render(<Editor />);
    const field = screen.getByRole('textbox') as HTMLTextAreaElement;
    const query = 'MATCH (p:Pod) RETURN p';
    field.setSelectionRange(0, query.length);
    fireEvent.click(await screen.findByLabelText('Auto-refresh interval, 2s'));
    fireEvent.click(screen.getByText('5 seconds'));
    expect(onSubmit).toHaveBeenCalledWith(field.value, query, 5);
    fireEvent.click(screen.getByText('Stop refreshing'));
    expect(screen.getByText('Run query')).toBeEnabled();
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });

  test('submits query when button is clicked', () => {
    const mockOnSubmit = vi.fn();
    render(
      <QueryInput
        onSubmit={mockOnSubmit}
        isLoading={false}
        queryStatus={null}
        isHistoryModalOpen={false}
        setIsHistoryModalOpen={() => {}}
        isPanelOpen={true}
      />
    );

    const textarea = screen.getByPlaceholderText('Your Cyphernetes query here...');
    fireEvent.change(textarea, { target: { value: 'MATCH (n) RETURN n' } });

    const submitButton = screen.getByText('Run query');
    fireEvent.click(submitButton);

    expect(mockOnSubmit).toHaveBeenCalledWith('MATCH (n) RETURN n', null, 0);
  });

  test('uses textarea offsets for selected text from a CRLF runbook', () => {
    const onSubmit = vi.fn();
    const last = 'MATCH (d:Deployment) RETURN d.metadata.name';
    const query = '// note\r\nMATCH (s:Service) RETURN s;\r\n' + last;
    render(<QueryInput value={query} onSubmit={onSubmit} isLoading={false} queryStatus={null}
      isHistoryModalOpen={false} setIsHistoryModalOpen={() => {}} isPanelOpen runbook />);
    const field = screen.getByRole('textbox') as HTMLTextAreaElement;
    field.setSelectionRange(field.value.indexOf(last), field.value.length);
    fireEvent.click(screen.getByText('Run query'));
    expect(onSubmit).toHaveBeenCalledWith(query, last, 0);
  });

  test('disables submit button when loading', () => {
    render(
      <QueryInput
        onSubmit={() => {}}
        isLoading={true}
        queryStatus={null}
        isHistoryModalOpen={false}
        setIsHistoryModalOpen={() => {}}
        isPanelOpen={true}
      />
    );

    const submitButton = screen.getByText('Executing...');
    expect(submitButton).toBeDisabled();
  });

  test('displays context information when loaded', async () => {
    await act(async () => {
      render(
        <QueryInput
          onSubmit={() => {}}
          isLoading={false}
          queryStatus={null}
          isHistoryModalOpen={false}
          setIsHistoryModalOpen={() => {}}
          isPanelOpen={true}
        />
      );
    });

    // Wait for the context info to be displayed
    await waitFor(() => {
      expect(screen.getByText('test-context')).toBeInTheDocument();
      expect(screen.getByText('test-namespace')).toBeInTheDocument();
    });

    // Verify the fetch was called correctly
    expect(mockFetch).toHaveBeenCalledWith('/api/context');
  });

  test('handles context API error gracefully', async () => {
    // Mock a failed API response
    mockFetch.mockResolvedValueOnce({
      ok: false,
      status: 500,
      statusText: 'Internal Server Error'
    });

    const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

    await act(async () => {
      render(
        <QueryInput
          onSubmit={() => {}}
          isLoading={false}
          queryStatus={null}
          isHistoryModalOpen={false}
          setIsHistoryModalOpen={() => {}}
          isPanelOpen={true}
        />
      );
    });

    // Wait for the error to be logged
    await waitFor(() => {
      expect(consoleSpy).toHaveBeenCalled();
    });

    // Context indicator should not be rendered
    expect(screen.queryByText('test-context')).not.toBeInTheDocument();
    expect(screen.queryByText('test-namespace')).not.toBeInTheDocument();

    consoleSpy.mockRestore();
  });
});
