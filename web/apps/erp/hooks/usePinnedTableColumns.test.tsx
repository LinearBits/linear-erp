/**
 * @vitest-environment happy-dom
 */
import { useRef } from 'react';
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { usePinnedTableColumns } from './usePinnedTableColumns';

afterEach(cleanup);

function Harness({
  pinnedCount,
  hasSelection = false,
}: {
  readonly pinnedCount: number;
  readonly hasSelection?: boolean;
}) {
  const ref = useRef<HTMLDivElement>(null);
  usePinnedTableColumns(ref, pinnedCount, hasSelection, `${pinnedCount}:${hasSelection}`);
  return (
    <div ref={ref}>
      <table>
        <thead>
          <tr>
            {hasSelection && <th>Select</th>}
            <th>Name</th>
            <th>Email</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            {hasSelection && <td>[ ]</td>}
            <td>Alice</td>
            <td>alice@acme.example</td>
          </tr>
        </tbody>
      </table>
    </div>
  );
}

describe('usePinnedTableColumns', () => {
  it('applies and clears .erp-col-pinned with edge marker on headers and body cells', () => {
    const { container, rerender } = render(<Harness pinnedCount={1} hasSelection />);
    const pinned = container.querySelectorAll('.erp-col-pinned');
    // Checkbox column + 1 pinned data column across header & body row = 4 cells.
    expect(pinned.length).toBe(4);
    const edges = container.querySelectorAll('[data-pinned-edge="true"]');
    expect(edges.length).toBe(2);
    expect(edges[0]?.textContent).toBe('Name');
    expect(edges[1]?.textContent).toBe('Alice');

    rerender(<Harness pinnedCount={0} hasSelection />);
    expect(container.querySelectorAll('.erp-col-pinned').length).toBe(0);
    expect(container.querySelectorAll('[data-pinned-edge="true"]').length).toBe(0);
  });
});
