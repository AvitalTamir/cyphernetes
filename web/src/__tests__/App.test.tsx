import React from 'react';
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react';
import { expect, test, describe, vi, beforeEach } from 'vitest';
import { executeQuery, loadTrace } from '../api/queryApi';
import App from '../App';

// Mock the entire queryApi module
vi.mock('../api/queryApi', () => ({
  executeQuery: vi.fn(),
  loadTrace: vi.fn(),
  fetchAutocompleteSuggestions: vi.fn().mockResolvedValue([]),
}));

// Mock child components
vi.mock('../components/QueryInput', () => ({
  default: ({ onSubmit, onChange, onTrace, value, refreshing, onStop }: any) => (
    <>
    <button onClick={() => onTrace('ingress/shop')}>Trace</button>
    <button onClick={() => onChange('MATCH (a:Service) RETURN a; MATCH (b:Pod) RETURN b', true)}>Load</button>
    <button onClick={() => onSubmit('MATCH (p:Pod) RETURN p', null, 5)}>Refresh</button>
    <button onClick={() => onSubmit('MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod) RETURN s, p')}>Optional</button>
    {refreshing && <button onClick={onStop}>Stop</button>}
    <output>{value}</output>
    <button onClick={() => {
      console.log('QueryInput: onSubmit called');
      onSubmit(value || 'MATCH (n) RETURN n');
    }} data-testid="mock-query-input">
      Mock QueryInput
    </button>
    </>
  ),
}));

vi.mock('../components/ResultsDisplay', () => ({
  default: ({ result }: any) => {
    console.log('ResultsDisplay: Rendering with result:', result);
    return <div data-testid="results-display">{result}</div>;
  },
}));

vi.mock('../components/GraphVisualization', () => {
  return {
    default: React.forwardRef((props: any, ref: any) => {
      React.useImperativeHandle(ref, () => ({
        resetGraph: vi.fn(),
      }));
      const node = { dataRefIds: new Set(['p']), kind: 'Pod', name: 'api', namespace: 'prod' };
      return <div data-testid="mock-graph-visualization" data-graph={props.data}
        onClick={() => props.onExpand('MATCH (s:Service)->(p:Pod) RETURN s, p')}
        onMouseEnter={() => props.onNodeHover(new Set([node]))}>
        Mock GraphVisualization
      </div>;
    }),
  };
});

describe('App Component', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    console.log('Test: beforeEach called');
  });

  test('renders child components', () => {
    console.log('Test: Rendering App component');
    render(<App />);

    expect(screen.getByText('Mock QueryInput')).toBeDefined();
    expect(screen.getByTestId('results-display')).toBeDefined();
    expect(screen.getByTestId('mock-graph-visualization')).toBeDefined();
    console.log('Test: Child components rendered successfully');
  });

  test('submits query and updates results', async () => {
    console.log('Test: Starting submit query test');
    const mockQueryResult = {
      result: JSON.stringify({ data: [{ name: "test result", metadata: { managedFields: {} } }] }),
      graph: JSON.stringify({ Nodes: [], Edges: [] }),
    };
    (executeQuery as jest.Mock).mockResolvedValue(mockQueryResult);
    console.log('Test: Mock query result set up');

    console.log('Test: Rendering App component');
    render(<App />);

    const queryInput = screen.getByTestId('mock-query-input');
    console.log('Test: Found query input');
    
    await act(async () => {
      console.log('Test: Clicking query input');
      fireEvent.click(queryInput);
    });

    console.log('Test: Waiting for executeQuery to be called');
    await waitFor(() => {
      expect(executeQuery).toHaveBeenCalledWith('MATCH (n) RETURN n');
    });
    console.log('Test: executeQuery was called');

    console.log('Test: Waiting for results to update');
    await waitFor(() => {
      const resultsDisplay = screen.getByTestId('results-display');
      console.log('Test: Current results display content:', resultsDisplay.textContent);
      expect(resultsDisplay.textContent).toContain('"name": "test result"');
    }, { timeout: 10000 });
    console.log('Test: Results updated successfully');
  }, 15000);

  test('filters managed fields when checkbox is checked', async () => {
    console.log('Test: Starting filter managed fields test');
    const mockQueryResult = {
      result: JSON.stringify({
        data: [
          {
            name: "test result",
            metadata: {
              managedFields: { some: "data" },
              otherField: "should remain"
            },
            nestedObject: {
              metadata: {
                managedFields: { some: "nested data" },
                otherNestedField: "should also remain"
              }
            }
          }
        ]
      }),
      graph: JSON.stringify({ Nodes: [], Edges: [] }),
    };
    (executeQuery as jest.Mock).mockResolvedValue(mockQueryResult);

    render(<App />);

    // Submit a query
    const queryInput = screen.getByTestId('mock-query-input');
    await act(async () => {
      fireEvent.click(queryInput);
    });

    // Wait for results to appear and check if managedFields are filtered
    await waitFor(() => {
      const resultsDisplay = screen.getByTestId('results-display');
      expect(resultsDisplay.textContent).toContain('"otherField": "should remain"');
      expect(resultsDisplay.textContent).toContain('"otherNestedField": "should also remain"');
      expect(resultsDisplay.textContent).not.toContain('"managedFields"');
    }, { timeout: 3000 });

    console.log('Test: Filter managed fields test completed');
  });

  test('hovering filters same-named rows by namespace', async () => {
    vi.mocked(executeQuery).mockResolvedValue({
      result: JSON.stringify({ p: [
        { name: 'api', $: { kind: 'Pod', metadata: { namespace: 'prod' } } },
        { name: 'api', metadata: { namespace: 'dev' } },
      ] }),
      graph: JSON.stringify({ Nodes: [], Edges: [] }),
    });
    render(<App />);
    fireEvent.click(screen.getByTestId('mock-query-input'));
    const results = screen.getByTestId('results-display');
    await waitFor(() => expect(results.textContent).toContain('dev'));
    fireEvent.mouseEnter(screen.getByTestId('mock-graph-visualization'));
    expect(results.textContent).toContain('prod');
    expect(results.textContent).not.toContain('dev');
  });

  test('inspection keeps optional projections aligned', async () => {
    const rows = {s: [{name: 'checkout'}, {name: 'catalog'}], p: [null, {name: 'api'}]};
    vi.mocked(executeQuery).mockResolvedValue({result: JSON.stringify(rows), graph: ''});
    render(<App />);
    await act(async () => fireEvent.click(screen.getByText('Optional')));
    fireEvent.mouseEnter(screen.getByTestId('mock-graph-visualization'));
    expect(JSON.parse(screen.getByTestId('results-display').textContent!)).toEqual(rows);
  });

  test('shows a trace, expands without replaying the editor and keeps both graphs', async () => {
    vi.mocked(loadTrace).mockResolvedValue({
      query: 'MATCH (i:Ingress) RETURN i', findings: [{message: 'Service not found'}],
      graph: {Nodes: [{Name: 'shop'}]},
    });
    vi.mocked(executeQuery).mockResolvedValue({
      result: '{}', graph: JSON.stringify({Nodes: [{Name: 'checkout'}]}),
    });
    render(<App />);
    fireEvent.click(screen.getByText('Trace'));
    await screen.findByText('MATCH (i:Ingress) RETURN i');
    expect(screen.getByTestId('results-display')).toHaveTextContent('Service not found');
    const graph = screen.getByTestId('mock-graph-visualization');
    await act(async () => fireEvent.click(graph));
    expect(executeQuery).toHaveBeenCalledExactlyOnceWith('MATCH (s:Service)->(p:Pod) RETURN s, p', true);
    expect(JSON.parse(graph.dataset.graph!).Nodes).toEqual([{Name:'shop'}, {Name:'checkout'}]);
  });

  test('opening a saved query clears the trace without executing the query', async () => {
    vi.mocked(loadTrace).mockResolvedValue({
      query: 'MATCH (i:Ingress) RETURN i', findings: [{message: 'Missing Service'}], graph: {Nodes: [{Name: 'shop'}]},
    });
    render(<App />);
    await act(async () => fireEvent.click(screen.getByText('Trace')));
    expect(screen.getByText('ingress/shop')).toBeInTheDocument();
    fireEvent.click(screen.getByText('Load'));
    expect(screen.queryByText('ingress/shop')).toBeNull();
    expect(screen.getByTestId('results-display')).toBeEmptyDOMElement();
    expect(screen.getByTestId('mock-graph-visualization')).not.toHaveAttribute('data-graph');
    expect(executeQuery).not.toHaveBeenCalled();
  });

  test('opens a runbook without executing, then reads every statement and retains nulls', async () => {
    vi.mocked(executeQuery).mockResolvedValueOnce({result: '{"a":["x","x"]}', graph: ''})
      .mockResolvedValueOnce({result: '{"b":[null,"y"]}', graph: ''});
    render(<App />);
    fireEvent.click(screen.getByText('Load'));
    expect(executeQuery).not.toHaveBeenCalled();
    await act(async () => fireEvent.click(screen.getByTestId('mock-query-input')));
    expect(vi.mocked(executeQuery).mock.calls).toEqual([
      ['MATCH (a:Service) RETURN a', true], ['MATCH (b:Pod) RETURN b', true],
    ]);
    expect(JSON.parse(screen.getByTestId('results-display').textContent!)).toEqual({a: ['x', 'x'], b: [null, 'y']});
  });

  test('only schedules another read after the previous one finishes and stops on demand', async () => {
    vi.useFakeTimers();
    try {
      vi.mocked(executeQuery).mockResolvedValue({result: '{"p":[{"name":"api"},{"name":"other"}]}', graph: ''});
      render(<App />);
      await act(async () => fireEvent.click(screen.getByText('Refresh')));
      fireEvent.mouseEnter(screen.getByTestId('mock-graph-visualization'));
      await act(async () => { await vi.advanceTimersByTimeAsync(5000); });
      expect(JSON.parse(screen.getByTestId('results-display').textContent!)).toEqual({p: [{name: 'api'}]});
      expect(vi.mocked(executeQuery).mock.calls).toEqual([
        ['MATCH (p:Pod) RETURN p', true], ['MATCH (p:Pod) RETURN p', true],
      ]);
      fireEvent.click(screen.getByText('Stop'));
      await act(async () => { await vi.advanceTimersByTimeAsync(5000); });
      expect(executeQuery).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });
});
