// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import StandardLayoutPage from './StandardLayoutPage';

const request = vi.fn();
let canCreate = true;
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => canCreate }));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    children,
    actions,
  }: {
    readonly title: string;
    readonly children: ReactNode;
    readonly actions?: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (...args: unknown[]) => request(...args) as Promise<unknown>,
}));

function Location() {
  return <output aria-label="Address">{useLocation().search}</output>;
}

function renderPage() {
  return render(
    <MemoryRouter>
      <StandardLayoutPage />
      <Location />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  canCreate = true;
  resetErpResourcesForTests();
  request.mockReset();
  request.mockResolvedValue({
    data: { content: '<html>\n<body>{{document.number}}</body>\n</html>' },
  });
});
afterEach(cleanup);

describe('StandardLayoutPage', () => {
  it('navigates matching source lines and wraps to the first match', async () => {
    renderPage();
    const input = await screen.findByRole('searchbox', { name: 'Find in standard layout' });
    fireEvent.change(input, { target: { value: 'HTML' } });
    expect(screen.getByText('Line 1 · 2 matching lines')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next match' }));
    expect(screen.getByText('Line 3 · 2 matching lines')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next match' }));
    expect(screen.getByText('Line 1 · 2 matching lines')).toBeTruthy();
  });

  it('previews a selected document type and opens a copy in the designer', async () => {
    request.mockImplementation((path: string) =>
      Promise.resolve({
        data: path.endsWith('/preview')
          ? { html: '<p>Quotation</p>' }
          : { content: '<p>{{document.number}}</p>' },
      }),
    );
    renderPage();
    fireEvent.change(await screen.findByRole('combobox', { name: 'Document type' }), {
      target: { value: 'quotation' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Preview layout' }));
    const preview = await screen.findByTitle('Standard Quotation preview');
    expect(preview.getAttribute('sandbox')).toBe('');
    expect(request).toHaveBeenLastCalledWith(
      '/api/v1/templates/preview',
      expect.objectContaining({
        body: { category: 'quotation', content: '<p>{{document.number}}</p>' },
      }),
    );
    fireEvent.click(screen.getByRole('link', { name: 'Customize a copy' }));
    expect(screen.getByLabelText('Address').textContent).toBe('?kind=quotation&from=standard');
  });

  it('keeps copy creation unavailable without creation permission', async () => {
    canCreate = false;
    renderPage();
    await screen.findByRole('region', { name: 'Standard layout markup' });
    expect(screen.queryByRole('button', { name: 'Customize a copy' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Preview layout' }));
    expect(screen.queryByRole('link', { name: 'Customize a copy' })).toBeNull();
  });

  it('shows the built-in markup and its length', async () => {
    renderPage();
    const markup = await screen.findByRole('region', { name: 'Standard layout markup' });
    expect(markup.textContent).toContain('{{document.number}}');
    expect(screen.getByText('3 lines')).toBeTruthy();
  });

  it('offers a retry when the layout could not load', async () => {
    request.mockRejectedValueOnce(new Error('The server is down.'));
    renderPage();
    expect(await screen.findByText('Could not load the standard layout')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('region', { name: 'Standard layout markup' })).toBeTruthy();
  });
});
