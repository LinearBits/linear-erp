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

  it('builds the personal subtitle from the modules the viewer can open', async () => {
    mocks.visible = (mod) => mod.category === 'Learning';
    renderHome();
    expect(screen.getByText('Personal account · Learning active')).toBeTruthy();
    expect(screen.queryByText(/Jobs, Palaces & Tools/)).toBeNull();
  });

  it('shows the Career tile for Jobs viewers and links into Jobs', async () => {
    renderHome();
    expect(await screen.findByRole('heading', { name: 'Career' })).toBeTruthy();
    expect(screen.getByText('Active applications')).toBeTruthy();
    expect(screen.getByText('6')).toBeTruthy();
    expect(screen.getByText('Onsite · Acme')).toBeTruthy();
    expect(screen.getByText('5')).toBeTruthy();

    fireEvent.click(screen.getByRole('link', { name: 'Open Jobs' }));
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/jobs');
  });

  it('leaves the Career tile out without Jobs access', async () => {
    mocks.visible = (mod) => mod.id !== 'career-jobs';
    renderHome();
    await Promise.resolve();
    expect(screen.queryByRole('heading', { name: 'Career' })).toBeNull();
    expect(mocks.getJobsSummary).not.toHaveBeenCalled();
  });

  it('stays quiet when the Jobs tracker cannot be read', async () => {
    mocks.getJobsSummary.mockRejectedValue(new Error('offline'));
    renderHome();
    await vi.waitFor(() => expect(mocks.getJobsSummary).toHaveBeenCalled());
    expect(screen.queryByRole('heading', { name: 'Career' })).toBeNull();
    expect(screen.getByRole('heading', { name: /Personal & Learning Workspace/ })).toBeTruthy();
  });

  it('describes empty Career activity in plain language', async () => {
    mocks.getJobsSummary.mockResolvedValue({
      ...summary,
      saved: 0,
      applied: 0,
      interviewing: 0,
      offer: 0,
      unread: 0,
      nextInterview: null,
    });
    renderHome();
    expect(await screen.findByText('You’re caught up')).toBeTruthy();
    expect(screen.getByText('No active applications')).toBeTruthy();
    expect(screen.getByText('None scheduled')).toBeTruthy();
  });

  it('opens Platform Admin on the ERP Platform Ops module', () => {
    mocks.canLaunchPlatformAdmin = true;
    renderHome();
    fireEvent.click(screen.getByRole('button', { name: 'Platform Admin' }));
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/admin/erp');
  });

  it('finds accessible destinations and restores the directory when cleared', async () => {
    mocks.visible = (mod) => mod.id !== 'career-jobs';
    renderHome();
    const search = screen.getByRole('searchbox', { name: 'Find a module or screen' });
    fireEvent.change(search, { target: { value: 'memory palaces' } });
    expect(
      screen.getByRole('region', { name: 'Matching screens' }).querySelector('a'),
    ).toBeTruthy();
    fireEvent.change(search, { target: { value: 'job tracker' } });
    expect(screen.getByText('No modules or screens match.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(screen.queryByRole('region', { name: 'Matching screens' })).toBeNull();
    expect(await screen.findByRole('heading', { name: 'Learning Pulse' })).toBeTruthy();
  });

  it('shows valid personal shortcuts and omits unavailable saved paths', async () => {
    updateErpPrefs((p) =>
      withRecent(
        withPinToggled(p, ERP_PERSONAL_SCOPE, {
          path: '/learn/memory/palaces',
          label: 'Memory Palaces',
          moduleId: 'palaces',
        }),
        ERP_PERSONAL_SCOPE,
        {
          path: '/learn/memory/city/rooms',
          label: 'Room library',
          moduleId: 'big-o-city',
        },
      ),
    );
    updateErpPrefs((p) =>
      withPinToggled(p, ERP_PERSONAL_SCOPE, {
        path: '/learn/memory/palaces/retired-screen',
        label: 'Retired screen',
        moduleId: 'palaces',
      }),
    );
    renderHome();
    expect(await screen.findByRole('heading', { name: 'Learning Pulse' })).toBeTruthy();
    expect(screen.getByText('Practice & Trace')).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Workspace totals' })).toBeTruthy();
    expect(screen.getByRole('link', { name: /^Modules on \d/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /^Screens \d/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Pinned \d/ }));
    expect(screen.getByRole('region', { name: 'Pinned' }).contains(document.activeElement)).toBe(
      true,
    );
    expect(screen.getByRole('region', { name: 'Continue' })).toBeTruthy();
    expect(screen.queryByText('Retired screen')).toBeNull();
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
      screen.getByRole('button', { name: 'Expand workspace details' }).getAttribute('aria-expanded'),
    ).toBe('false');
    localStorage.removeItem('lb:erp-home-view');
    localStorage.removeItem('lb:erp-home-personal-banner');
  });
});
