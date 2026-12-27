// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { fetchDependencies } from '@erp/hooks/automationSync';
import { WhereUsedPanel } from './WhereUsedPanel';

vi.mock('@erp/hooks/automationSync', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/automationSync')>()),
  fetchDependencies: vi.fn(),
}));

beforeEach(() => resetErpResourcesForTests());
afterEach(cleanup);

it('offers to load the list again when it fails', async () => {
  vi.mocked(fetchDependencies).mockRejectedValueOnce(new Error('Server down'));
  render(
    <MemoryRouter>
      <WhereUsedPanel kind="rule" id="r1" />
    </MemoryRouter>,
  );
  expect(await screen.findByText(/Could not load what uses this/)).toBeTruthy();
  vi.mocked(fetchDependencies).mockResolvedValue({ workflows: [], entities: [] } as never);
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('No workflow uses this rule yet.')).toBeTruthy();
});

it('says that the app itself checks a built-in rule no workflow uses', async () => {
  vi.mocked(fetchDependencies).mockResolvedValue({
    workflows: [],
    entities: ['SalesOrder', 'Quotation'],
    module: 'sales',
  } as never);
  render(
    <MemoryRouter>
      <WhereUsedPanel kind="rule" id="sales.credit_check" />
    </MemoryRouter>,
  );
  const panel = await screen.findByRole('region', { name: 'Where used' });
  await screen.findByText('No workflow uses it as well.');
  expect(panel.textContent).toContain(
    'The Sales app checks this rule for: sales orders, quotations',
  );
});

it('names no app for a table of the company’s own', async () => {
  vi.mocked(fetchDependencies).mockResolvedValue({
    workflows: [],
    entities: [],
    module: 'custom',
  } as never);
  render(
    <MemoryRouter>
      <WhereUsedPanel kind="rule" id="custom.delivery_zones" />
    </MemoryRouter>,
  );
  expect(await screen.findByText('No workflow uses this rule yet.')).toBeTruthy();
  expect(screen.queryByText(/app checks this rule/)).toBeNull();
});
