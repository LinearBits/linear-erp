// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import IndustryPacksPage from './IndustryPacksPage';

const request = vi.fn();
const toast = vi.fn();
let admin = true;

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: (...args: unknown[]) => toast(...args) as unknown }),
}));

vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={`${title} panel`}>
      {actions}
      {children}
    </section>
  ),
}));
vi.mock('@erp/components/Sheet', () => ({
  Sheet: ({
    open,
    title,
    footer,
    children,
  }: {
    readonly open: boolean;
    readonly title: string;
    readonly footer?: ReactNode;
    readonly children: ReactNode;
  }) =>
    open ? (
      <div role="dialog" aria-label={title}>
        {children}
        {footer}
      </div>
    ) : null,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => admin && permission === 'platform:manage',
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (...args: unknown[]) => request(...args) as Promise<unknown>,
}));

const packs = {
  version: '1.0.0',
  packs: [
    {
      id: 'pack.retail',
      name: 'Retail starter pack',
      description: 'A shop with a till.',
      industries: ['retail'],
      apps: [
        { id: 'pos', title: 'Point of Sale', enabled: true },
        { id: 'loyalty', title: 'Loyalty', enabled: false },
      ],
      bundles: [
        {
          id: 'doc.receipt.thermal',
          kind: 'receipt_template',
          name: 'Thermal receipt',
          description: 'An 80 mm till receipt.',
        },
      ],
    },
    {
      id: 'pack.fnb',
      name: 'F&B / café starter pack',
      description: 'A café counter.',
      industries: ['fnb'],
      apps: [{ id: 'tips', title: 'Tips', enabled: false }],
      bundles: [
        { id: 'logic.promotions.stack', kind: 'logic', name: 'Permissive promotion stacking' },
      ],
    },
  ],
};

const applied = {
  pack: 'pack.retail',
  version: '1.0.0',
  apps: [
    { id: 'pos', name: 'Point of Sale', status: 'already_present' },
    { id: 'loyalty', name: 'Loyalty', status: 'applied' },
  ],
  bundles: [
    {
      id: 'doc.receipt.thermal',
      kind: 'receipt_template',
      name: 'Thermal receipt',
      status: 'skipped',
      reason: 'the Sales app is off',
    },
  ],
};

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderPage(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/templates/packs${search}`]}>
      <IndustryPacksPage />
      <Where />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  resetErpResourcesForTests();
  admin = true;
  toast.mockReset();
  request.mockReset();
  request.mockImplementation((path: string, init?: { method?: string }) =>
    Promise.resolve({ data: init?.method === 'POST' && path.endsWith('/apply') ? applied : packs }),
  );
});
afterEach(cleanup);

describe('IndustryPacksPage', () => {
  it('filters packs by required apps and bundle types and restores the list', async () => {
    renderPage();
    fireEvent.change(await screen.findByRole('combobox', { name: 'Creates' }), {
      target: { value: 'logic' },
    });
    expect(screen.getByRole('region', { name: 'F&B / café starter pack panel' })).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'App readiness' }), {
      target: { value: 'ready' },
    });
    expect(screen.queryByRole('button', { name: 'Apply pack' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Reset filters' }));
    expect(screen.getByRole('region', { name: 'Retail starter pack panel' })).toBeTruthy();
  });

  it('keeps the last result available when returning to the original contents', async () => {
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    fireEvent.click(within(panel).getByRole('button', { name: 'Apply pack' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Apply pack' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Review pack contents' }));
    expect(screen.getByRole('region', { name: 'What the pack creates' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show last result' }));
    expect(screen.getByRole('region', { name: 'Created' })).toBeTruthy();
  });

  it('does not report success for an incomplete apply response', async () => {
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    request.mockResolvedValueOnce({ data: { ...applied, bundles: [] } });
    fireEvent.click(within(panel).getByRole('button', { name: 'Apply pack' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Apply pack' }));
    expect(await screen.findByText(/application result was incomplete/)).toBeTruthy();
    expect(toast).not.toHaveBeenCalled();
  });

  it('lists the packs and what each turns on and creates', async () => {
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    expect(within(panel).getByText('Point of Sale · on')).toBeTruthy();
    expect(within(panel).getByText('Loyalty · turns on')).toBeTruthy();
    expect(within(panel).getByText('Thermal receipt')).toBeTruthy();
    expect(within(panel).getByText('Receipt template')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /F&B \/ café starter pack/ }));
    expect(
      await screen.findByRole('region', { name: 'F&B / café starter pack panel' }),
    ).toBeTruthy();
    expect(
      within(screen.getByRole('region', { name: 'What the pack creates' })).getByText(
        'Business rule',
      ),
    ).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?pack=pack.fnb');
  });

  it('finds packs by included apps and templates, restoring the selected pack on clear', async () => {
    renderPage('?pack=pack.fnb');
    const input = await screen.findByRole('searchbox', { name: 'Search packs' });
    fireEvent.change(input, { target: { value: 'Loyalty thermal' } });
    expect(screen.getByText(/1 of 2 apps on/)).toBeTruthy();
    expect(screen.getByRole('region', { name: 'Retail starter pack panel' })).toBeTruthy();
    fireEvent.change(input, { target: { value: 'unknown' } });
    expect(screen.getByText('Try a pack, app or template name.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Apply pack' })).toBeNull();
    fireEvent.change(input, { target: { value: '' } });
    expect(screen.getByRole('region', { name: 'F&B / café starter pack panel' })).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?pack=pack.fnb');
  });

  it('dismisses a pending review if its pack disappears on refresh', async () => {
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    fireEvent.click(within(panel).getByRole('button', { name: 'Apply pack' }));
    expect(screen.getByRole('dialog')).toBeTruthy();
    request.mockResolvedValueOnce({ data: { ...packs, packs: packs.packs.slice(1) } });
    act(() => invalidateErpResources('templates:packs'));
    await screen.findByRole('region', { name: 'F&B / café starter pack panel' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(request.mock.calls.some(([path]) => String(path).endsWith('/apply'))).toBe(false);
  });

  it('opens the pack named in the URL', async () => {
    renderPage('?pack=pack.fnb');
    expect(
      await screen.findByRole('region', { name: 'F&B / café starter pack panel' }),
    ).toBeTruthy();
  });

  it('applies a pack after confirming, and shows what happened to each item', async () => {
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    fireEvent.click(within(panel).getByRole('button', { name: 'Apply pack' }));
    const dialog = screen.getByRole('dialog', { name: 'Apply the Retail starter pack' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply pack' }));

    await waitFor(() =>
      expect(request).toHaveBeenCalledWith('/api/v1/plugins/packs/pack.retail/apply', {
        method: 'POST',
        body: { language: 'en' },
      }),
    );
    const results = await screen.findByRole('region', { name: 'Created' });
    expect(within(results).getByText('Skipped')).toBeTruthy();
    expect(within(results).getByText('the Sales app is off')).toBeTruthy();
    const apps = screen.getByRole('region', { name: 'Apps' });
    expect(within(apps).getByText('Already there')).toBeTruthy();
    expect(within(apps).getByText('Applied')).toBeTruthy();
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('shows what the server could not apply as failed', async () => {
    request.mockImplementation((path: string, init?: { method?: string }) =>
      Promise.resolve({
        data:
          init?.method === 'POST' && path.endsWith('/apply')
            ? {
                ...applied,
                bundles: [
                  {
                    id: 'doc.receipt.thermal',
                    kind: 'receipt_template',
                    name: 'Thermal receipt',
                    status: 'failed',
                    reason: 'could not be applied; apply the pack again to retry',
                  },
                ],
              }
            : packs,
      }),
    );
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    fireEvent.click(within(panel).getByRole('button', { name: 'Apply pack' }));
    const dialog = screen.getByRole('dialog', { name: 'Apply the Retail starter pack' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply pack' }));

    const results = await screen.findByRole('region', { name: 'Created' });
    expect(within(results).getByText('Failed')).toBeTruthy();
    expect(
      within(results).getByText('could not be applied; apply the pack again to retry'),
    ).toBeTruthy();
    expect(toast).toHaveBeenCalledWith(
      'Retail starter pack: 1 applied, 1 already there, 0 skipped, 1 failed',
      'error',
    );
  });

  it('re-reads the packs and apps when an apply fails, since some apps may be on', async () => {
    request.mockImplementation((_path: string, init?: { method?: string }) =>
      init?.method === 'POST'
        ? Promise.reject(new Error('The server could not apply the pack.'))
        : Promise.resolve({ data: packs }),
    );
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    const reads = () =>
      request.mock.calls.filter(([path]) => path === '/api/v1/plugins/packs').length;
    const before = reads();
    fireEvent.click(within(panel).getByRole('button', { name: 'Apply pack' }));
    const dialog = screen.getByRole('dialog', { name: 'Apply the Retail starter pack' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply pack' }));

    expect(await screen.findByText('The server could not apply the pack.')).toBeTruthy();
    await waitFor(() => expect(reads()).toBeGreaterThan(before));
  });

  it('keeps the packs on screen and says so when a re-read fails', async () => {
    renderPage();
    await screen.findByRole('region', { name: 'Retail starter pack panel' });
    request.mockRejectedValueOnce(new Error('The server is down.'));
    act(() => invalidateErpResources('templates:packs'));

    const notice = (
      await screen.findByText('Could not load the packs. The server is down.')
    ).closest('[role="status"]');
    expect(notice).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('region', { name: 'Retail starter pack panel' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Apply pack' }).hasAttribute('disabled')).toBe(true);
  });

  it('leaves applying to an administrator', async () => {
    admin = false;
    renderPage();
    const panel = await screen.findByRole('region', { name: 'Retail starter pack panel' });
    expect(within(panel).queryByRole('button', { name: 'Apply pack' })).toBeNull();
    expect(within(panel).getByText('An administrator applies packs')).toBeTruthy();
  });
});
