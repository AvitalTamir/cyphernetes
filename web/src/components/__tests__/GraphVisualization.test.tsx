import React from 'react';
import { render, fireEvent } from '@testing-library/react';
import { expect, test, describe, beforeEach, vi } from 'vitest';
import GraphVisualization from '../GraphVisualization';

// Mock react-force-graph-2d
vi.mock('react-force-graph-2d', () => ({
  __esModule: true,
  default: React.forwardRef(({ graphData, onNodeHover }: any, ref: any) => (
    <div ref={ref}>
      {graphData.nodes.map((node: any) => (
        <button key={node.id} onMouseEnter={() => onNodeHover(node)}>{node.id}</button>
      ))}
    </div>
  )),
}));

describe('GraphVisualization Component', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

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
    const { getByText, getAllByRole } = render(<GraphVisualization data={data} onNodeHover={onNodeHover} />);
    expect(getAllByRole('button').map(button => button.textContent)).toEqual(expect.arrayContaining([
      'east/Pod/prod/api', 'west/Pod/dev/api', 'east/Service/dev/api',
    ]));
    fireEvent.mouseEnter(getByText('east/Pod/dev/api'));
    const [node, neighbor] = onNodeHover.mock.calls[0][0];
    expect(node.dataRefIds).toEqual(new Set(['p', 'alias']));
    expect(node.links).toHaveLength(1);
    expect(neighbor.id).toBe('east/Service/dev/api');
  });
});
