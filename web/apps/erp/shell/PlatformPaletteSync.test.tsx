/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { getAdminUrl } from '@/lib/adminUrl';
import { createTestRuntime } from '@/lib/runtime/createAppRuntime';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import {
  clearPlatformPaletteCommands,
  usePlatformPaletteCommands,
} from '@/lib/search/platformModulePalette';
import { resetErpSessionForTests } from '@erp-platform/api/session';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates/templateLibrary';
import { ERP_MODULE_MENUS } from './moduleMenu';
import { isErpOnlyHref } from './screens';

const SURFACE_WITH_SHEET = ERP_MODULE_MENUS.flatMap((menu) => menu.entities ?? []).find(
  (entity) => entity.allowCreate && !entity.createPage,
)!;

const mock = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
  isGuest: false,
  canOpenAdmin: false,
  canLaunchPlatformAdmin: false,
  impersonating: false,
}));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return { ...actual, navigateToAppUrl: (url: string) => mock.navigateToAppUrl(url) };
});

vi.mock('@/platform/session/authContext', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/platform/session/authContext')>();
  return {
    ...actual,
    useAuthOptional: () =>
      mock.isGuest ? null : { isAnonymous: false, impersonating: mock.impersonating, userId: 'u1' },
  };
});

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({
    data: mock.isGuest ? undefined : { canLaunchPlatformAdmin: mock.canLaunchPlatformAdmin },
    loading: false,
    error: null,
  }),
}));

vi.mock('@erp/hooks/useErpViewerAccess', () => ({
  useErpViewerAccess: () => ({
    isPersonalMode: true,
    isGuest: mock.isGuest,
    canOpenAdmin: mock.canOpenAdmin,
    canViewModule: () => true,
    canViewPage: () => true,
  }),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/apps/erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({ data: undefined, loading: false, error: null }),
  };
});

vi.mock('@erp/components/automationIndex', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/components/automationIndex')>()),
  fetchRuleIndex: async () => [
    {
      key: 'pricing.resolve',
      title: 'Pricing resolution',
      module: 'sales',
      description: '',
    },
  ],
  fetchWorkflowIndex: async () => [
    {
      id: 'wf-1',
      name: 'Low stock alert',
      enabled: false,
      trigger: 'erp_event',
    },
  ],
}));

vi.mock('@erp/hooks/useErpHost', () => ({
  usePlatformHostValue: () => ({
    isFlagEnabled: () => true,
    navigate: (url: string) => mock.navigateToAppUrl(url),
  }),
}));

import { PlatformPaletteSync } from './PlatformPaletteSync';

function SnapshotProbe({
  onCommands,
}: {
  onCommands: (cmds: ReturnType<typeof usePlatformPaletteCommands>) => void;
}) {
  const cmds = usePlatformPaletteCommands();
  onCommands(cmds);
  return null;
}

describe('PlatformPaletteSync (unified Cmd+K module source)', () => {
  let runtime = createTestRuntime();

  beforeEach(() => {
    runtime = createTestRuntime();
    vi.clearAllMocks();
    clearPlatformPaletteCommands(runtime);
    resetErpSessionForTests();
    mock.isGuest = false;
    mock.canOpenAdmin = false;
    mock.canLaunchPlatformAdmin = false;
    mock.impersonating = false;
    window.history.replaceState(null, '', '/erp/workspace');
  });

  afterEach(() => {
    cleanup();
    clearPlatformPaletteCommands(runtime);
    runtime.dispose();
  });

  it('publishes ERP screens, quick-create actions, and navigates via navigateToAppUrl', () => {
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    const sales = commands.find((c) => c.label === 'Sales');
    expect(sales).toBeTruthy();
    sales!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith('/erp/sales');
  });

  it('opens a create form with a saved template chosen', async () => {
    resetTemplateLibrariesForTests();
    localStorage.clear();
    const surface = SURFACE_WITH_SHEET;
    const saved = templateLibrary('erp', `entity:${surface.entity}`).save({
      title: 'Weekly box',
      payload: { notes: 'Leave at the door' },
    });
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    await waitFor(() => expect(commands.some((c) => c.label.endsWith(': Weekly box'))).toBe(true));
    commands.find((c) => c.label.endsWith(': Weekly box'))!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith(
      expect.stringMatching(new RegExp(`^/erp/.+[?&]new=1&template=${saved.id}$`)),
    );
  });

  it('lists the first template of a kind the next time the palette opens', async () => {
    resetTemplateLibrariesForTests();
    localStorage.clear();
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    // `GlobalSearchHost` mounts it with each opening and takes it away on close.
    const palette = (isOpen: boolean) => (
      <RuntimeProvider runtime={runtime}>
        {isOpen && <PlatformPaletteSync />}
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>
    );
    const { rerender } = render(palette(true));
    await waitFor(() => expect(commands.length).toBeGreaterThan(0));
    rerender(palette(false));
    templateLibrary('erp', `entity:${SURFACE_WITH_SHEET.entity}`).save({
      title: 'First box',
      payload: {},
    });
    rerender(palette(true));
    await waitFor(() => expect(commands.some((c) => c.label.endsWith(': First box'))).toBe(true));
  });

  it('makes every business rule and workflow a command that opens it', async () => {
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    await waitFor(() => expect(commands.some((c) => c.label === 'Pricing resolution')).toBe(true));
    const rule = commands.find((c) => c.label === 'Pricing resolution');
    expect(rule?.hint).toBe('Business rule');
    expect(rule?.keywords).toContain('pricing.resolve');
    rule!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith(
      '/erp/workflow/logic-studio?rule=pricing.resolve',
    );
    await waitFor(() => expect(commands.some((c) => c.label === 'Low stock alert')).toBe(true));
    const workflow = commands.find((c) => c.label === 'Low stock alert');
    expect(workflow?.hint).toBe('Workflow · paused');
    workflow!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith('/erp/workflow/canvas/wf-1');
    const tree = commands.find((c) => c.label === 'New decision tree');
    tree!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith('/erp/workflow/logic?new=tree');
    commands.find((c) => c.label === 'Add a rule')!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith('/erp/workflow/logic?new=rule');
  });

  it('scopes Admin console to Learn mode and ERP platform to ERP mode for non-impersonating admins', () => {
    mock.canOpenAdmin = true;
    mock.canLaunchPlatformAdmin = true;
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    window.history.replaceState(null, '', '/learn');
    const learnView = render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    const adminCmd = commands.find((c) => c.label === 'Admin console');
    expect(adminCmd).toBeTruthy();
    expect(commands.find((c) => c.label === 'ERP platform')).toBeUndefined();
    expect(commands.find((c) => c.label === 'Sales')).toBeUndefined();
    adminCmd!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith(getAdminUrl());
    learnView.unmount();

    window.history.replaceState(null, '', '/erp/workspace');
    const erpView = render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    const erpAdminCmd = commands.find((c) => c.label === 'ERP platform');
    expect(erpAdminCmd).toBeTruthy();
    expect(commands.find((c) => c.label === 'Admin console')).toBeUndefined();
    expect(commands.find((c) => c.label === 'Practice & Trace')).toBeUndefined();
    erpAdminCmd!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith(getAdminUrl('erp'));
    erpView.unmount();

    window.history.replaceState(null, '', '/jobs/pipeline');
    const jobsView = render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    expect(
      commands.some(
        (c) =>
          c.id.startsWith('mod-screen:/jobs') ||
          c.keywords?.includes('career-jobs') ||
          c.keywords?.includes('resume-parser'),
      ),
    ).toBe(true);
    expect(commands.find((c) => c.label === 'Sales')).toBeUndefined();
    expect(commands.find((c) => c.label === 'LinearBits Learn')).toBeUndefined();
    jobsView.unmount();

    mock.impersonating = true;
    window.history.replaceState(null, '', '/erp/workspace');
    render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    expect(commands.find((c) => c.label === 'ERP platform')).toBeUndefined();
  });

  it('restricts Learn guests to native Learn screens and excludes /jobs, /erp routes, and admin items', () => {
    window.history.replaceState(null, '', '/learn');
    mock.isGuest = true;
    mock.canOpenAdmin = true;
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <RuntimeProvider runtime={runtime}>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </RuntimeProvider>,
    );
    expect(commands.length).toBeGreaterThan(0);
    expect(commands.find((c) => c.label === 'Admin console')).toBeUndefined();
    expect(commands.find((c) => c.label === 'Open Animation Hub')).toBeUndefined();
    expect(commands.find((c) => c.label === 'Sales')).toBeUndefined();
    expect(
      commands.find((c) => c.id.includes('career-jobs') || c.keywords?.includes('career-jobs')),
    ).toBeUndefined();
    for (const cmd of commands) cmd.run();
    const opened = mock.navigateToAppUrl.mock.calls.map(([url]) => url as string);
    expect(opened.some((url) => url.startsWith('/learn'))).toBe(true);
    expect(opened.some((url) => url.startsWith('/jobs'))).toBe(false);
    expect(opened.filter(isErpOnlyHref)).toEqual([]);
  });
});
