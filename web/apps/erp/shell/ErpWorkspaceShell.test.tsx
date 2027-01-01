// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { Link, MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';

function Page() {
  useUnsavedChanges(true);
  return <p>Form with edits</p>;
}

vi.mock('@erp/shell/moduleRegistry', () => ({
  ERP_MODULES: [],
  loadLogicFlowDialog: vi.fn(),
  loadPosCustomerScreenPage: vi.fn(),
  loadPosTerminalPage: vi.fn(),
  loadSharedWorkflowPage: vi.fn(),
}));
vi.mock('@erp/components/ErpRegistry', () => ({
  ErpRegistryProvider: ({ children }: { readonly children: ReactNode }) => children,
}));
vi.mock('@erp/shell/WorkspaceGate', () => ({
  WorkspaceGate: ({ children }: { readonly children: ReactNode }) => children,
}));
vi.mock('@erp/shell/ErpLayout', () => ({
  ErpLayout: ({ children }: { readonly children: ReactNode }) => (
    <>
      <Link to="/erp/sales">Sales</Link>
      {children}
    </>
  ),
}));
vi.mock('@erp/shell/ErpRoutes', () => ({ ErpRoutes: () => <Page /> }));

import { ErpWorkspaceShell } from './ErpWorkspaceShell';

/** happy-dom has no `window.event`, which browsers set while a listener runs. */
const holder = window as unknown as { event: unknown };
beforeEach(() => {
  holder.event = { type: 'click' };
});
afterEach(() => {
  holder.event = undefined;
  cleanup();
});

it('asks before a menu link leaves a page with unsaved edits', () => {
  render(
    <MemoryRouter initialEntries={['/erp/finance']}>
      <ErpWorkspaceShell />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole('link', { name: 'Sales' }));
  expect(screen.getByRole('alertdialog', { name: 'Discard changes?' })).toBeTruthy();
});
