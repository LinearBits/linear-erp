// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PanelError } from '../pages/ProductDetailParts';
import { ProductCard, productView } from './ProductCard';

afterEach(cleanup);

describe('catalog card and panel failure', () => {
  it('names the card link by the product and describes it with price and stock', () => {
    render(
      <MemoryRouter>
        <ul>
          <ProductCard
            view={productView(
              { id: 'p7', name: 'Tee', price: 19.5, is_active: false, unit_of_measure: 'pcs' },
              undefined,
            )}
            onHand={3}
            showStock
            showPicture={false}
            currency={undefined}
          />
        </ul>
      </MemoryRouter>,
    );
    const link = screen.getByRole('link', { name: 'Tee (inactive)' });
    const detailId = link.getAttribute('aria-describedby') ?? '';
    const detail = document.getElementById(detailId);
    expect(detail?.textContent).toContain('19.5');
    expect(detail?.textContent).toContain('3 pcs');
  });

  it('shows a panel read that failed as the failure card with a retry', () => {
    const onRetry = vi.fn();
    render(<PanelError what="stock" error="Server unavailable" onRetry={onRetry} />);
    expect(screen.getByRole('alert').textContent).toContain('Could not load stock.');
    expect(screen.getByText('Server unavailable')).toBeTruthy();
    screen.getByRole('button', { name: 'Try again' }).click();
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});
