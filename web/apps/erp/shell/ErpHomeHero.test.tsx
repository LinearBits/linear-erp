/**
 * @vitest-environment happy-dom
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { ErpHomeHero } from './ErpHomeHero';

afterEach(cleanup);

describe('ErpHomeHero', () => {
  it('names every role the person holds, not only the first', () => {
    render(
      <ErpHomeHero
        displayName="Corner Shop"
        parentWorkspaceName="Corner Group"
        isPersonalMode={false}
        activeAreas=""
        roles={['Cashier', 'Accountant']}
        modulesOnCount={3}
        totalScreens={20}
        pinnedCount={0}
        dashboardHref="/erp/dashboard"
        onOpenPalette={vi.fn()}
        onFocusPinned={vi.fn()}
      />,
      { wrapper: MemoryRouter },
    );
    expect(screen.getByText('Cashier, Accountant · Corner Group')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open Dashboard' }).getAttribute('href')).toBe(
      '/erp/dashboard',
    );
  });
});
