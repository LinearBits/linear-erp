/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { ErpBoard } from './ErpBoard';

afterEach(cleanup);

it('indexes each card once and preserves order, visibility and move permissions', () => {
  const items = ['a', 'b', 'c', 'hidden'];
  const columnOf = vi.fn((id: string) =>
    id === 'hidden' ? 'unknown' : id === 'b' ? 'done' : 'open',
  );
  const itemKey = vi.fn((id: string) => id);
  const columns = ['open', 'done', 'closed'].map((id) => ({ id, title: id }));
  const { container } = render(
    <ErpBoard
      label="Index test"
      items={items}
      columns={columns}
      columnOf={columnOf}
      itemKey={itemKey}
      renderCard={(id) => id}
      onMove={vi.fn()}
      canMove={(id, to) => id === 'a' && to === 'done'}
    />,
  );
  expect(
    Array.from(container.querySelectorAll('[data-board-card]'), (card) =>
      card.getAttribute('data-board-card'),
    ),
  ).toEqual(['a', 'c', 'b']);
  expect(container.querySelectorAll('[draggable="true"]')).toHaveLength(1);
  expect(screen.getAllByRole('option').map((o) => o.textContent)).toContain('done');
  expect(screen.queryByRole('option', { name: 'closed' })).toBeNull();
  expect(columnOf).toHaveBeenCalledTimes(items.length);
  expect(itemKey).toHaveBeenCalledTimes(items.length);
  fireEvent.click(screen.getByRole('button', { name: 'Collapse done column' }));
  fireEvent.click(screen.getByRole('button', { name: 'Expand done column' }));
  expect(columnOf).toHaveBeenCalledTimes(items.length);
});
