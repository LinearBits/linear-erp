// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TaskList } from './TaskList';

const columns = [{ id: 'todo', title: 'To do' }];
const outside = [{ id: 't1', title: 'Archived chore', status: 'archived' }];

afterEach(cleanup);

function renderList(onClearFilters?: () => void) {
  render(
    <MemoryRouter>
      <TaskList
        label="Tasks"
        idPrefix="list-status"
        columns={columns}
        tasks={outside}
        columnOf={(task) => String(task['status'])}
        currency="USD"
        showLinked
        showStatus={false}
        query="chore"
        onClearFilters={onClearFilters}
      />
    </MemoryRouter>,
  );
}

describe('TaskList', () => {
  it('offers to clear the filters when no group is left to show', () => {
    const clear = vi.fn();
    renderList(clear);
    expect(screen.getByText('No tasks match')).toBeTruthy();
    expect(screen.getByText('Change the filters above to see more of the work.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(clear).toHaveBeenCalledTimes(1);
  });

  it('says nothing matches without a clear action when the page has no filters to clear', () => {
    renderList();
    expect(screen.getByText('No tasks match')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Clear filters' })).toBeNull();
  });
});
