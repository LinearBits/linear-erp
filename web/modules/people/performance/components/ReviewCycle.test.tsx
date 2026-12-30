// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { Review } from '../lib/performanceHub';
import { ReviewCycle } from './ReviewCycle';

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderFailed(onRetry: () => void) {
  render(
    <MemoryRouter initialEntries={['/erp/performance']}>
      <ReviewCycle
        reviews={[]}
        stageOf={(review) => review.stage}
        onMove={async () => undefined}
        canMove={() => false}
        nameOf={(id) => id}
        canCreate={false}
        loading={false}
        failed
        error="Offline"
        onRetry={onRetry}
      />
    </MemoryRouter>,
  );
}

function Shortcuts() {
  const keys = usePageShortcuts();
  return (
    <ul aria-label="On this page">
      {keys.map(({ key, label }) => (
        <li key={`${key} ${label}`}>{`${key} ${label}`}</li>
      ))}
    </ul>
  );
}

const listedKeys = () =>
  within(screen.getByRole('list', { name: 'On this page' }))
    .queryAllByRole('listitem')
    .map((item) => item.textContent);

function draft(id: string, employeeId: string): Review {
  return {
    id,
    employeeId,
    reviewerId: 'e9',
    name: '',
    start: '2026-01-01',
    end: '2026-06-30',
    score: null,
    stage: 'draft',
    updatedAt: '',
  };
}

function renderCycle(
  reviews: readonly Review[],
  canMove = (_review: Review, _to: string) => false,
) {
  render(
    <MemoryRouter initialEntries={['/erp/performance']}>
      <ReviewCycle
        reviews={reviews}
        stageOf={(review) => review.stage}
        onMove={async () => undefined}
        canMove={canMove}
        nameOf={(id) => id}
        canCreate={false}
        loading={false}
        failed={false}
        error={null}
        onRetry={() => undefined}
      />
      <Shortcuts />
    </MemoryRouter>,
  );
}

describe('ReviewCycle', () => {
  it('keeps reviewer search and the actionable queue across board and list modes', () => {
    const reviews: Review[] = [
      { ...draft('r1', 'e1'), reviewerId: 'boss', score: 4 },
      { ...draft('r2', 'e2'), reviewerId: 'boss' },
      { ...draft('r3', 'e3'), reviewerId: 'other', stage: 'approved', score: 5 },
    ];
    renderCycle(reviews, (review, to) => review.id === 'r1' && to === 'submitted');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a review' }), {
      target: { value: 'boss' },
    });
    const queue = screen.getByRole('combobox', { name: 'Review queue' });
    fireEvent.change(queue, { target: { value: 'actionable' } });
    expect(screen.getByText('e1')).toBeTruthy();
    expect(screen.queryByText('e2')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = within(screen.getByRole('table', { name: 'Reviews in the cycle' }));
    expect(table.getByText('e1')).toBeTruthy();
    fireEvent.change(queue, { target: { value: 'unscored' } });
    expect(table.getByText('e2')).toBeTruthy();
    expect(table.queryByText('e1')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a review' }), {
      target: { value: 'other' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('e3')).toBeTruthy();
  });

  it('lists the row cursor keys for the shortcuts sheet only while the list shows reviews', () => {
    renderCycle([draft('r1', 'e1')]);
    expect(listedKeys()).toEqual([]);
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(listedKeys()).toEqual(['j Next row', 'k Previous row', 'Enter Open row']);
    cleanup();

    renderCycle([]);
    expect(screen.getByRole('table', { name: 'Reviews in the cycle' })).toBeTruthy();
    expect(listedKeys()).toEqual([]);
  });

  it('keeps a failed read padded inside the section in both layouts', () => {
    const retry = vi.fn();
    renderFailed(retry);
    const boardAlert = screen.getByRole('alert');
    expect(boardAlert.textContent).toContain('Reviews could not load');
    expect(boardAlert.closest('[data-padded]')).not.toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const listAlert = screen.getByRole('alert');
    expect(listAlert.textContent).toContain('Offline');
    expect(listAlert.closest('[data-padded]')).not.toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('sorts the list by a column and opens the review under the j/k cursor', () => {
    const names = new Map([
      ['e1', 'Cleo'],
      ['e2', 'Ana'],
    ]);
    const review = (id: string, employeeId: string, end: string, score: number): Review => ({
      id,
      employeeId,
      reviewerId: 'e9',
      name: '',
      start: `${end.slice(0, 4)}-01-01`,
      end,
      score,
      stage: 'draft',
      updatedAt: '',
    });
    function Where() {
      return <output aria-label="Location">{useLocation().search}</output>;
    }
    render(
      <MemoryRouter initialEntries={['/erp/performance']}>
        <ReviewCycle
          reviews={[review('r1', 'e1', '2026-06-30', 3), review('r2', 'e2', '2025-12-31', 5)]}
          stageOf={(r) => r.stage}
          onMove={async () => undefined}
          canMove={() => false}
          nameOf={(id) => names.get(id) ?? id}
          canCreate={false}
          loading={false}
          failed={false}
          error={null}
          onRetry={() => undefined}
        />
        <Where />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Reviews in the cycle' });
    const order = () =>
      within(table)
        .getAllByRole('link')
        .map((link) => link.textContent);
    expect(order()).toEqual(['Cleo', 'Ana']);
    fireEvent.click(within(table).getByRole('button', { name: 'Score' }));
    expect(order()).toEqual(['Cleo', 'Ana']);
    fireEvent.click(within(table).getByRole('button', { name: 'Score' }));
    expect(order()).toEqual(['Ana', 'Cleo']);

    fireEvent.keyDown(document.body, { key: 'j' });
    expect(table.querySelector('[data-active="true"]')?.textContent).toContain('Ana');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?record=r2');
  });
});
