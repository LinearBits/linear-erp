// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useSettingsNavigationGuard } from '@erp/hooks/useErpConfiguration';
import { SettingsWorkspace } from './SettingsWorkspace';

const mocks = vi.hoisted(() => ({
  bootstrapData: undefined as { enabledModules?: string[] } | undefined,
  can: (() => true) as (permission: string | undefined) => boolean,
}));

const accept = () => true;

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: mocks.bootstrapData }),
  useErpCan: () => mocks.can,
  useErpCompany: () => ({ name: 'Test company' }),
}));
vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({ canViewModule: accept, canViewPage: accept }),
}));
vi.mock('./moduleMenu', () => ({
  ERP_MENU: [
    {
      id: 'settings',
      pages: [
        { path: '' },
        { path: 'all' },
        { path: 'companies' },
        { path: 'finance' },
        { path: 'preferences' },
      ],
    },
  ],
}));
vi.mock('./applicationConfiguration', () => ({
  applicationConfiguration: () => ({
    apps: [{ href: '/erp/settings/pos', title: 'Point of sale', icon: () => null, settings: [] }],
    appPath: () => undefined,
  }),
}));
vi.mock('./screens', () => ({
  savedScreenAvailable: (_module: unknown, href: string) =>
    [
      '/erp/settings',
      '/erp/settings/all',
      '/erp/settings/companies',
      '/erp/settings/finance',
      '/erp/settings/preferences',
    ].includes(href),
}));

type Guard = Parameters<typeof useSettingsNavigationGuard>[0];

function SettingsScreen({ guard }: { readonly guard?: Guard }) {
  const { pathname, search } = useLocation();
  useSettingsNavigationGuard(guard);
  return (
    <>
      <output aria-label="Current settings URL">
        {pathname}
        {search}
      </output>
      <Link to="/erp/settings/all?record=linked">Related record</Link>
      <a href="#editing">Editing section</a>
    </>
  );
}

function showSettings(guard?: Guard) {
  render(
    <MemoryRouter initialEntries={['/erp/settings/finance']}>
      <Routes>
        <Route element={<SettingsWorkspace />}>
          <Route path="erp/settings/finance" element={<SettingsScreen guard={guard} />} />
          <Route path="erp/settings/*" element={<SettingsScreen />} />
        </Route>
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.bootstrapData = undefined;
  mocks.can = accept;
});

describe('Settings workspace', () => {
  it('shows the company and filters settings navigation through route permissions', () => {
    showSettings();
    expect(screen.getByText('Test company')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'General settings' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Apps' })).toBeNull();
  });

  it('runs the active draft guard before leaving through the sidebar or search', () => {
    let resume: (() => void) | undefined;
    const guard = vi.fn((leave: () => void) => {
      resume = leave;
    });
    showSettings(guard);
    const currentUrl = () => screen.getByLabelText('Current settings URL').textContent;

    fireEvent.click(screen.getByRole('link', { name: 'General settings' }));
    expect(guard).toHaveBeenCalledTimes(1);
    expect(currentUrl()).toBe('/erp/settings/finance');

    fireEvent.change(screen.getByRole('searchbox', { name: 'Search all settings' }), {
      target: { value: 'tax and currency' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Find settings' }));
    expect(guard).toHaveBeenCalledTimes(2);
    expect(currentUrl()).toBe('/erp/settings/finance');

    act(() => resume?.());
    expect(currentUrl()).toBe('/erp/settings/all?q=tax+and+currency');
  });

  it('guards record links from a settings page and lets section anchors through', () => {
    let resume: (() => void) | undefined;
    const guard = vi.fn((leave: () => void) => {
      resume = leave;
    });
    showSettings(guard);
    fireEvent.click(screen.getByRole('link', { name: 'Editing section' }));
    expect(guard).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('link', { name: 'Related record' }));
    expect(guard).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText('Current settings URL').textContent).toBe('/erp/settings/finance');
    act(() => resume?.());
    expect(guard).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText('Current settings URL').textContent).toBe(
      '/erp/settings/all?record=linked',
    );
  });

  it('redirects employees without settings:view from /erp/settings to Preferences and hides admin sections', () => {
    mocks.bootstrapData = { enabledModules: ['settings', 'pos'] };
    mocks.can = (permission) => permission !== 'settings:view';
    render(
      <MemoryRouter initialEntries={['/erp/settings']}>
        <Routes>
          <Route element={<SettingsWorkspace />}>
            <Route path="erp/settings" element={<SettingsScreen />} />
            <Route path="erp/settings/preferences" element={<SettingsScreen />} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );

    expect(screen.getByLabelText('Current settings URL').textContent).toBe(
      '/erp/settings/preferences',
    );
    expect(screen.queryByRole('link', { name: 'Companies' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Point of sale' })).toBeNull();
    expect(screen.queryByRole('searchbox', { name: 'Search all settings' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Preferences' })).toBeTruthy();
  });
});
