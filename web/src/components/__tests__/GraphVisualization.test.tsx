import React from 'react';
import { render, fireEvent, within } from '@testing-library/react';
import { expect, test, describe, afterEach, vi } from 'vitest';
import GraphVisualization from '../GraphVisualization';

describe('GraphVisualization Component', () => {
  afterEach(() => { vi.unstubAllGlobals(); });

  test('distinguishes an empty editor from a query with no matches', () => {
    const view = render(<GraphVisualization data={null} onNodeHover={vi.fn()} />);
    expect(view.getByText('Run a query to map resources')).toBeDefined();
    view.rerender(<GraphVisualization data='{"Nodes":[]}' onNodeHover={vi.fn()} />);
    expect(view.getByText('No matching resources')).toBeDefined();
  });

  test('labels the shop trace and fits the map after zoom and keyboard inspection', () => {
    const nodes = ['Ingress/shop', 'Service/checkout', 'Service/missing', 'EndpointSlice/checkout-abcd', 'Pod/checkout-1', 'Event/checkout-1.probe'];
    const edge = (a: number, b: number, Type: string, Evidence?: string) => ({ From: nodes[a], To: nodes[b], Type, Evidence });
    const data = JSON.stringify({
      Nodes: nodes.map(id => ({ Kind: id.split('/')[0], Name: id.split('/')[1] })),
      Edges: [edge(0, 1, 'ROUTE', 'shop.example.com/checkout references Service checkout'), edge(0, 2, 'ROUTE'),
        edge(1, 3, 'SERVICE_HAS_ENDPOINTSLICE'), edge(1, 4, 'SERVICE_EXPOSE_POD'),
        edge(3, 4, 'ENDPOINTSLICE_TARGET_POD'), edge(4, 5, 'POD_WARNING')],
    });
    const view = render(<GraphVisualization data={data} onNodeHover={vi.fn()} />);
    const map = view.getByLabelText('Resource map');
    const positions = nodes.map(name => view.getByRole('button', {name}).getAttribute('transform'));
    expect(new Set(positions).size).toBe(6);
    expect(view.getByText('/checkout')).toBeDefined();
    expect(view.getByText('EndpointSlice')).toBeDefined();
    expect(view.getByText('checkout-abcd')).toBeDefined();
    const transform = () => map.querySelector('g')!.getAttribute('transform');
    const fit = transform();
    fireEvent.click(view.getByRole('button', {name: 'Zoom in'}));
    expect(transform()).not.toBe(fit);
    fireEvent.keyDown(view.getByRole('button', {name: 'Pod/checkout-1'}), {key: 'Enter'});
    expect(view.getByRole('complementary')).toBeDefined();
    fireEvent.click(view.getByRole('button', {name: 'Fit view'}));
    expect(view.queryByRole('complementary')).toBeNull();
    expect(transform()).toBe(fit);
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
    expect(getAllByRole('button').map(button => button.getAttribute('aria-label'))).toEqual(expect.arrayContaining([
      'east/Pod/prod/api', 'west/Pod/dev/api', 'east/Service/dev/api',
    ]));
    fireEvent.mouseEnter(getByRole('button', {name: 'east/Pod/dev/api'}));
    const [node, neighbor] = onNodeHover.mock.calls[0][0];
    expect(node.dataRefIds).toEqual(new Set(['p', 'alias']));
    expect(node.links).toHaveLength(1);
    expect(neighbor.id).toBe('east/Service/dev/api');
  });

  test('draws a single arrow from the consumer and clears inspection when it disappears', () => {
    const config = { Kind: 'ConfigMap', Name: 'settings' };
    const edge = { From: 'ConfigMap/settings', To: 'Deployment/checkout', Type: 'CONFIGMAP_INSPEC_DEPLOYMENTS' };
    const data = JSON.stringify({
      Nodes: [config, { Kind: 'Deployment', Name: 'checkout' }],
      Edges: [edge, { ...edge, From: edge.To, To: edge.From }],
    });
    const onNodeHover = vi.fn();
    const view = render(<GraphVisualization data={data} onNodeHover={onNodeHover} />);
    fireEvent.click(view.getByRole('button', {name: edge.To}));
    const [consumer, dependency] = onNodeHover.mock.calls[0][0];
    expect(consumer.links).toHaveLength(1);
    expect(consumer.links[0].source).toBe(consumer);
    expect(consumer.links[0].target).toBe(dependency);
    view.rerender(<GraphVisualization data={JSON.stringify({Nodes: [config]})} onNodeHover={onNodeHover} />);
    expect(onNodeHover).toHaveBeenLastCalledWith(new Set());
    expect(view.queryByRole('complementary')).toBeNull();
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
    expect(onExpand).toHaveBeenCalledWith('MATCH (a:Service {name: "checkout", namespace: "shop"})->(b:deployments.apps {namespace: "shop"}) RETURN a, b');
    view.rerender(<GraphVisualization allNamespaces data={data} onNodeHover={onNodeHover} onExpand={onExpand} />);
    fireEvent.click(details.getByRole('button', { name: 'Expand' }));
    expect(onExpand).toHaveBeenLastCalledWith('MATCH (a:Service {name: "checkout", namespace: "shop"})->(b:deployments.apps) RETURN a, b');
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
