/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetAppSidebarPrefsForTests, setAppSidebarBehavior } from '@/shell/chrome';
import { DEFAULT_ERP_PREFS, readErpPrefs, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpSidebarHost } from './ErpSidebarHost';

vi.mock('@erp/hooks/useAutoWorkspaceConnect', () => ({ useAutoWorkspaceConnect: () => undefined }));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({ useErpWorkspaces: () => ({ data: undefined }) }));
vi.mock('./ErpRailSkeleton', () => ({
  ERP_RAIL_EXPANDED_W: '13.5rem',
  useCompactErpRail: () => false,
}));
vi.mock('./ErpSidebarContent', () => ({
  ErpSidebarContent: () => <nav>Sidebar body</nav>,
}));

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  window.localStorage.clear();
  resetAppSidebarPrefsForTests();
});

describe('ErpSidebarHost resize handle', () => {
  it('hides the resize handle in hover-expandable mode and resizes when pinned Expanded', () => {
    const view = render(<ErpSidebarHost />);
    expect(screen.queryByRole('separator', { name: 'Resize sidebar' })).toBeNull();
    view.unmount();

    setAppSidebarBehavior('open');
    render(<ErpSidebarHost />);
    const sep = screen.getByRole('separator', { name: 'Resize sidebar' });
    expect(sep.getAttribute('aria-valuenow')).toBe('216');

    fireEvent.keyDown(sep, { key: 'ArrowRight' });
    expect(readErpPrefs().railWidth).toBe(228);

    fireEvent.keyDown(sep, { key: 'ArrowLeft' });
    expect(readErpPrefs().railWidth).toBe(216);

    fireEvent.doubleClick(sep);
    expect(readErpPrefs().railWidth).toBeUndefined();
  });
});
