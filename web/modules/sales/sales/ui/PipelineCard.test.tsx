// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { PIPELINES } from '../lib/pipeline';
import { PipelineCard } from './PipelineCard';

afterEach(cleanup);

const quote = {
  id: 'q-1',
  quotation_number: 'Q-0012',
  customer_name: 'Acme',
  total: 1200,
  status: 'sent',
  valid_until: '2026-12-04',
};

function renderCard(showDates: boolean) {
  render(
    <MemoryRouter>
      <PipelineCard
        spec={PIPELINES.quotations}
        record={quote}
        today="2026-12-02"
        money={(value) => `$${value}`}
        showDates={showDates}
      />
    </MemoryRouter>,
  );
}

describe('PipelineCard', () => {
  it('describes the card by its date line, which its label leaves out', () => {
    renderCard(true);
    const card = screen.getByRole('link', { name: 'Q-0012, Acme, $1200' });
    expect(card.getAttribute('aria-describedby')).toBeTruthy();
    expect(screen.getByRole('link', { description: 'Expires in 2d' })).toBe(card);
  });

  it('points at no description while dates are hidden', () => {
    renderCard(false);
    const card = screen.getByRole('link', { name: 'Q-0012, Acme, $1200' });
    expect(card.hasAttribute('aria-describedby')).toBe(false);
    expect(screen.queryByText('Expires in 2d')).toBeNull();
  });
});
