/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { isPersonalReady, type PlatformModule } from '@linearbits/sdk';
import type { JobsSummary } from '@/platform/api/jobsSummaryApi';
import { ERP_MODULES } from './moduleRegistry';

const mocks = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
  getJobsSummary: vi.fn(),
  visible: (() => true) as (mod: { id: string; category: string }) => boolean,
  canLaunchPlatformAdmin: false,
}));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return { ...actual, navigateToAppUrl: (url: string) => mocks.navigateToAppUrl(url) };
});

vi.mock('@/platform/api/jobsSummaryApi', () => ({
  getJobsSummary: () => mocks.getJobsSummary(),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: 'user-1', loading: false }),
  useErpWorkspaces: () => ({
    data: {
      workspaces: [],
      invitations: [],
      canCreateWorkspace: true,
      canLaunchPlatformAdmin: mocks.canLaunchPlatformAdmin,
      moduleCount: 0,
    },
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
    open: vi.fn(),
  }),
  useErpCurrentWorkspace: () => undefined,
}));

vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isPersonalMode: true,
    canViewModule: (mod: PlatformModule) => isPersonalReady(mod) && mocks.visible(mod),
    canViewPage: () => true,
  }),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({ data: undefined, loading: false, error: null }),
  };
});

import {
  ERP_PERSONAL_SCOPE,
  updateErpPrefs,
  withPinToggled,
  withRecent,
} from '@erp/hooks/useErpPrefs';
import { activeAreasLabel, ErpHome } from './ErpHome';

const summary: JobsSummary = {
  saved: 4,
  applied: 3,
  interviewing: 2,
  offer: 1,
  appliedLast7: 2,
  unread: 5,
  actionRequired: 0,
  nextInterview: { title: 'Onsite · Acme', startsAt: '2099-01-02T15:00:00Z' },
};

function renderHome() {
  return render(
    <MemoryRouter initialEntries={['/']}>
      <ErpHome />
    </MemoryRouter>,
  );
}

describe('ErpHome', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.visible = () => true;
    mocks.canLaunchPlatformAdmin = false;
    mocks.getJobsSummary.mockResolvedValue(summary);
  });

  afterEach(cleanup);

  it('points personal users to invitations when self-service is off', () => {
    mocks.visible = (mod) => mod.id === 'learn-studio';
    renderHome();
    expect(screen.getByText(/Ask a workspace owner for an invitation/)).toBeTruthy();
    expect(screen.queryByText('Create company workspace')).toBeNull();
    expect(screen.getByRole('link', { name: 'Workspaces' }).getAttribute('href')).toBe(
      '/erp/workspaces',
    );
  });

  it('names the active areas in rail order', () => {
    const byId = (id: string) => ERP_MODULES.find((m) => m.id === id) as PlatformModule;
    expect(activeAreasLabel([])).toBe('');
    expect(activeAreasLabel([byId('palaces')])).toBe('Learning');
    expect(activeAreasLabel([byId('docs'), byId('career-jobs'), byId('palaces')])).toBe(
      'Learning, Career & Workspace',
    );
  });

  it('builds the workspace-setup subtitle strictly from standalone ERP modules', () => {
    mocks.visible = (mod) => mod.id === 'docs' || mod.category === 'Learning';
    renderHome();
    expect(screen.getByText('Workspace setup · Workspace active')).toBeTruthy();
    expect(screen.queryByText(/Personal account/)).toBeNull();
    expect(screen.queryByText(/Personal & Learning Workspace/)).toBeNull();
  });

  it('excludes Learn, Jobs, Games, and Company modules from ERP Home and its shortcuts', async () => {
    updateErpPrefs((p) =>
      withPinToggled(p, ERP_PERSONAL_SCOPE, {
        path: '/learn/memory/palaces',
        label: 'Memory Palaces',
        moduleId: 'palaces',
      }),
    );
    renderHome();
    await Promise.resolve();
    expect(screen.queryByRole('heading', { name: 'Learning Pulse' })).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Career' })).toBeNull();
    expect(screen.queryByRole('link', { name: /^Company site\b/i })).toBeNull();
    expect(screen.queryByRole('link', { name: /^Games\b/i })).toBeNull();
    expect(screen.queryByRole('link', { name: /^LinearBits Learn\b/i })).toBeNull();
    expect(screen.queryByRole('link', { name: /Memory Palaces/ })).toBeNull();
    expect(mocks.getJobsSummary).not.toHaveBeenCalled();
  });

  it('opens Platform Admin on the ERP Platform Ops module', () => {
    mocks.canLaunchPlatformAdmin = true;
    renderHome();
    fireEvent.click(screen.getByRole('button', { name: 'Platform Admin' }));
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/admin/erp');
  });

  it('finds accessible ERP destinations and restores the directory when cleared', async () => {
    renderHome();
    const search = screen.getByRole('searchbox', { name: 'Find a module or screen' });
    fireEvent.change(search, { target: { value: 'docs library' } });
    expect(
      screen.getByRole('region', { name: 'Matching screens' }).querySelector('a'),
    ).toBeTruthy();
    fireEvent.change(search, { target: { value: 'memory palaces' } });
    expect(screen.getByText('No modules or screens match.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(screen.queryByRole('region', { name: 'Matching screens' })).toBeNull();
    expect(screen.getByRole('link', { name: /Docs library/ })).toBeTruthy();
  });

  it('scopes search to a category and pins a result without leaving Home', () => {
    renderHome();
    const search = screen.getByRole('searchbox', { name: 'Find a module or screen' });
    const category = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Module category' });
    expect(category.id).toBe('erp-module-category');
    expect(category.name).toBe('module-category');
    fireEvent.keyDown(document.body, { key: '/' });
    expect(document.activeElement).toBe(search);
    fireEvent.change(category, { target: { value: 'Automation' } });
    fireEvent.change(search, { target: { value: 'docs library' } });
    expect(screen.getByText('No modules or screens match.')).toBeTruthy();
    fireEvent.change(category, { target: { value: 'Workspace' } });
    const pin = screen.getByRole('button', { name: 'Pin Docs library to the sidebar' });
    fireEvent.click(pin);
    expect(pin.getAttribute('aria-pressed')).toBe('true');
    fireEvent.keyDown(search, { key: 'Escape' });
    expect(category.value).toBe('');
    expect(screen.getByRole('region', { name: 'Pinned' }).textContent).toContain('Docs library');
    updateErpPrefs((prefs) => ({ ...prefs, pinned: {} }));
  });

  it('shows valid ERP shortcuts and omits unavailable saved paths', () => {
    updateErpPrefs((p) =>
      withRecent(
        withPinToggled(p, ERP_PERSONAL_SCOPE, {
          path: '/erp/docs',
          label: 'Docs library',
          moduleId: 'docs',
        }),
        ERP_PERSONAL_SCOPE,
        {
          path: '/erp/dev-tools',
          label: 'Developer tools',
          moduleId: 'dev-tools',
        },
      ),
    );
    updateErpPrefs((p) =>
      withPinToggled(p, ERP_PERSONAL_SCOPE, {
        path: '/erp/docs/retired-screen',
        label: 'Retired screen',
        moduleId: 'docs',
      }),
    );
    renderHome();
    expect(screen.getByRole('group', { name: 'Workspace totals' })).toBeTruthy();
    expect(screen.getByRole('link', { name: /^Modules on \d/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /^Screens \d/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Pinned \d/ }));
    expect(screen.getByRole('region', { name: 'Pinned' }).contains(document.activeElement)).toBe(
      true,
    );
    expect(screen.getByRole('region', { name: 'Continue' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Docs library' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Developer tools' })).toBeTruthy();
    expect(screen.queryByText('Retired screen')).toBeNull();
  });

  it('shortens record IDs without changing the saved destination', () => {
    const path = '/erp/docs/read/linear-pad/intro';
    const label = 'Doc · B509ea0b 4ae7 4b64 9185 91178cac58ac';
    updateErpPrefs((prefs) =>
      withRecent(prefs, ERP_PERSONAL_SCOPE, { path, label, moduleId: 'docs' }),
    );
    renderHome();
    const recent = screen.getByRole('link', { name: 'Doc · B509ea0b…58ac' });
    expect(recent.getAttribute('href')).toBe(path);
    expect(recent.getAttribute('title')).toBe(label);
  });

  it('shows the parent document on recent screens with the same title', () => {
    const pad = '/erp/docs/read/linear-pad/intro';
    const tools = '/erp/docs/read/linear-tools/intro';
    updateErpPrefs((prefs) => ({
      ...prefs,
      recents: {
        ...prefs.recents,
        [ERP_PERSONAL_SCOPE]: [pad, tools].map((path) => ({
          path,
          label: 'Doc · Intro',
          moduleId: 'docs',
        })),
      },
    }));
    renderHome();
    expect(
      screen.getByRole('link', { name: 'Doc · Intro · Linear pad' }).getAttribute('href'),
    ).toBe(pad);
    expect(
      screen.getByRole('link', { name: 'Doc · Intro · Linear tools' }).getAttribute('href'),
    ).toBe(tools);
  });

  it('switches module card density and collapses the workspace banner persistently', () => {
    localStorage.removeItem('lb:erp-home-view');
    localStorage.removeItem('lb:erp-home-personal-banner');
    const first = renderHome();

    const cardsBtn = screen.getByRole('button', { name: 'Cards' });
    const compactBtn = screen.getByRole('button', { name: 'Compact' });
    expect(compactBtn.getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(cardsBtn);
    expect(cardsBtn.getAttribute('aria-pressed')).toBe('true');
    expect(localStorage.getItem('lb:erp-home-view')).toBe('cards');

    const bannerToggle = screen.getByRole('button', { name: 'Collapse workspace details' });
    expect(bannerToggle.getAttribute('aria-expanded')).toBe('true');
    fireEvent.click(bannerToggle);
    expect(localStorage.getItem('lb:erp-home-personal-banner')).toBe('0');

    first.unmount();
    renderHome();
    expect(screen.getByRole('button', { name: 'Cards' }).getAttribute('aria-pressed')).toBe('true');
    expect(
      screen
        .getByRole('button', { name: 'Expand workspace details' })
        .getAttribute('aria-expanded'),
    ).toBe('false');
    localStorage.removeItem('lb:erp-home-view');
    localStorage.removeItem('lb:erp-home-personal-banner');
  });

  it('opens the workspace creation sheet directly from the Home banner', () => {
    localStorage.removeItem('lb:erp-home-personal-banner');
    mocks.canLaunchPlatformAdmin = true;
    renderHome();

    expect(screen.queryByRole('dialog', { name: 'New workspace' })).toBeNull();
    expect(screen.queryByLabelText('Business name')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Create company workspace' }));
    expect(screen.getByRole('dialog', { name: 'New workspace' })).toBeTruthy();
    expect(screen.getByLabelText('Business name')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog', { name: 'New workspace' })).toBeNull();
    localStorage.removeItem('lb:erp-home-personal-banner');
  });
});
