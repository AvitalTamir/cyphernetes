import React from 'react';
import { render, fireEvent, within } from '@testing-library/react';
import { expect, test, describe, afterEach, vi } from 'vitest';
import GraphVisualization from '../GraphVisualization';

// Mock react-force-graph-2d
vi.mock('react-force-graph-2d', () => ({
  __esModule: true,
  default: React.forwardRef(({ graphData, onNodeHover, onNodeClick }: any, ref: any) => {
    React.useImperativeHandle(ref, () => ({ centerAt: vi.fn(), zoom: vi.fn() }));
    return (
      <div>
        {graphData.nodes.map((node: any) => (
          <button key={node.id} onMouseEnter={() => onNodeHover(node)} onClick={() => onNodeClick(node)}>{node.id}</button>
        ))}
      </div>
    );
  }),
}));

describe('GraphVisualization Component', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  test('renders GraphVisualization component', () => {
    const { getByTestId } = render(
      <GraphVisualization data={null} onNodeHover={() => {}} />
    );
    expect(getByTestId('graph-container')).toBeDefined();
  });

  test('keeps same-named resources and their neighbors separate by context and namespace', () => {
    const pod = { Id: 'p', Kind: 'Pod', Name: 'api', Namespace: 'dev', Context: 'east' };
    const edge = { From: 'east/Pod/dev/api', To: 'east/Service/dev/api', Type: 'EXPOSE' };
    const data = JSON.stringify({
      Nodes: [
        pod, { ...pod, Id: 'alias' }, { ...pod, Namespace: 'prod' }, { ...pod, Context: 'west' },
        { ...pod, Kind: 'Service', Id: 's' },
      ],
      Edges: [edge, edge, { ...edge, To: 'missing' }],
    });
    const onNodeHover = vi.fn();
    const { getByRole, getAllByRole } = render(<GraphVisualization data={data} onNodeHover={onNodeHover} />);
    expect(getAllByRole('button').map(button => button.textContent)).toEqual(expect.arrayContaining([
      'east/Pod/prod/api', 'west/Pod/dev/api', 'east/Service/dev/api',
    ]));
    fireEvent.mouseEnter(getByRole('button', {name: 'east/Pod/dev/api'}));
    const [node, neighbor] = onNodeHover.mock.calls[0][0];
    expect(node.dataRefIds).toEqual(new Set(['p', 'alias']));
    expect(node.links).toHaveLength(1);
    expect(neighbor.id).toBe('east/Service/dev/api');
  });

  test('inspects every trace route to one backend and expands only the chosen kind', async () => {
    const service = { Id: 'service', Kind: 'Service', Namespace: 'shop', Name: 'checkout' };
    const edge = { From: 'Ingress/shop/store', To: 'Service/shop/checkout', Type: 'ROUTE' };
    const data = JSON.stringify({
      Nodes: [service, { ...service, Id: 'ingress', Kind: 'Ingress', Name: 'store' }],
      Edges: [{ ...edge, Evidence: '/cart references Service checkout' }, { ...edge, Evidence: '/pay references Service checkout' }],
    });
    const fetch = vi.fn().mockResolvedValue({
      ok: true, json: async () => ({ kinds: ['Pod', 'deployments.apps', '*', 'Pod) RETURN b'] }),
    });
    vi.stubGlobal('fetch', fetch);
    const onExpand = vi.fn();
    const onNodeHover = vi.fn();
    const view = render(<GraphVisualization data={data} onNodeHover={onNodeHover} onExpand={onExpand} />);
    expect(fetch).not.toHaveBeenCalled();
    fireEvent.change(view.getByLabelText('Inspect resource'), { target: { value: 'Service/shop/checkout' } });
    const details = within(view.getByRole('complementary'));
    expect(details.getByText('Ingress/shop/store')).toBeDefined();
    expect(details.getAllByText(/references Service checkout/)).toHaveLength(2);
    const select = await details.findByRole('combobox', { name: 'Related kind' });
    expect(fetch.mock.calls[0][0]).toBe('/api/relationships?kind=Service');
    expect(details.getAllByRole('option')).toHaveLength(3);
    fireEvent.change(select, { target: { value: 'deployments.apps' } });
    expect(onExpand).not.toHaveBeenCalled();
    fireEvent.click(details.getByRole('button', { name: 'Expand' }));
    expect(onExpand).toHaveBeenCalledWith('MATCH (a:Service {name: "checkout", namespace: "shop"})->(b:deployments.apps) RETURN a, b');
    fireEvent.click(details.getByRole('button', { name: 'Close details' }));
    expect(view.queryByRole('complementary')).toBeNull();
    expect(onNodeHover).toHaveBeenLastCalledWith(new Set());
  });

  test('skips expansion for context-specific nodes and unsafe identifiers', () => {
    const node = { Id: 'p', Kind: 'Pod', Namespace: 'dev', Name: 'api' };
    const data = JSON.stringify({ Nodes: [{ ...node, Context: 'east' }, { ...node, Kind: 'Pod) RETURN p' }] });
    vi.stubGlobal('fetch', vi.fn());
    const view = render(<GraphVisualization data={data} onNodeHover={vi.fn()} onExpand={vi.fn()} />);
    for (const name of ['east/Pod/dev/api', 'Pod) RETURN p/dev/api']) {
      fireEvent.click(view.getByRole('button', { name }));
      expect(view.getByText('No connections in this graph.')).toBeDefined();
      expect(fetch).not.toHaveBeenCalled();
    }
    view.rerender(<GraphVisualization data={null} onNodeHover={vi.fn()} />);
    expect(view.queryByRole('complementary')).toBeNull();
  });

  test('escapes the name of a cluster-scoped resource and omits its namespace', async () => {
    const data = JSON.stringify({ Nodes: [{ Id: 'n', Kind: 'Node', Name: 'api"node', Namespace: '' }] });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => ({ kinds: ['Pod'] }) }));
    const onExpand = vi.fn();
    const view = render(<GraphVisualization data={data} onNodeHover={vi.fn()} onExpand={onExpand} />);
    fireEvent.click(view.getByRole('button', { name: 'Node/api"node' }));
    fireEvent.change(await view.findByRole('combobox', {name: 'Related kind'}), { target: { value: 'Pod' } });
    fireEvent.click(view.getByRole('button', { name: 'Expand' }));
    expect(onExpand).toHaveBeenCalledWith('MATCH (a:Node {name: "api\\\"node"})->(b:Pod) RETURN a, b');
  });
});
