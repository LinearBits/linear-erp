// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { PerformanceFigures } from './PerformanceFigures';

afterEach(cleanup);

function renderScores(scored: number, average: number | null) {
  render(
    <MemoryRouter>
      <PerformanceFigures
        goals={null}
        goalsFailed
        reviews={{ awaiting: 0, scores: { buckets: [0, 0, 0, scored, 0], scored, average } }}
        showReviews
        year={null}
        busy={false}
      />
    </MemoryRouter>,
  );
}

describe('PerformanceFigures', () => {
  it('says how many reviews the average score comes from', () => {
    renderScores(1, 4);
    expect(screen.getByText('Out of 5, from 1 scored review')).toBeTruthy();
    cleanup();
    renderScores(3, 4);
    expect(screen.getByText('Out of 5, from 3 scored reviews')).toBeTruthy();
  });
});
