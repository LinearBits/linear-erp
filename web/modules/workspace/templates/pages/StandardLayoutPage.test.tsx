// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import StandardLayoutPage from './StandardLayoutPage';

const request = vi.fn();

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (...args: unknown[]) => request(...args) as Promise<unknown>,
}));

function renderPage() {
  return render(
    <MemoryRouter>
      <StandardLayoutPage />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  resetErpResourcesForTests();
  request.mockReset();
  request.mockResolvedValue({
    data: { content: '<html>\n<body>{{document.number}}</body>\n</html>' },
  });
});
afterEach(cleanup);

describe('StandardLayoutPage', () => {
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
