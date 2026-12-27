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
  expect(await screen.findByText('No workflows use this rule yet.')).toBeTruthy();
});
