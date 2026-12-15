/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, readErpPrefs, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpSidebarHost } from './ErpSidebarHost';

vi.mock('@erp/hooks/useAutoWorkspaceConnect', () => ({ useAutoWorkspaceConnect: () => undefined }));
vi.mock('./ErpRailSkeleton', () => ({
  ERP_RAIL_EXPANDED_W: '14.5rem',
  useCompactErpRail: () => false,
}));
vi.mock('./ErpSidebarContent', () => ({
  ErpSidebarContent: () => <nav>Sidebar body</nav>,
}));

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  window.localStorage.clear();
});

describe('ErpSidebarHost resize handle', () => {
  it('resizes sidebar width via keyboard arrows and resets on double-click', () => {
    render(<ErpSidebarHost />);
    const sep = screen.getByRole('separator', { name: 'Resize sidebar' });
    expect(sep.getAttribute('aria-valuenow')).toBe('232');

    fireEvent.keyDown(sep, { key: 'ArrowRight' });
    expect(readErpPrefs().railWidth).toBe(244);

    fireEvent.keyDown(sep, { key: 'ArrowLeft' });
    expect(readErpPrefs().railWidth).toBe(232);

    fireEvent.doubleClick(sep);
    expect(readErpPrefs().railWidth).toBeUndefined();
  });
});
