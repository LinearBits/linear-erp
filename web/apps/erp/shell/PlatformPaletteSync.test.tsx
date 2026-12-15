/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { getAdminUrl } from '@/lib/adminUrl';
import {
  clearPlatformPaletteCommands,
  usePlatformPaletteCommands,
} from '@/lib/search/platformModulePalette';
import { resetErpSessionForTests } from '@erp-platform/api/session';
import { isErpOnlyHref } from './screens';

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
  beforeEach(() => {
    vi.clearAllMocks();
    clearPlatformPaletteCommands();
    resetErpSessionForTests();
    mock.isGuest = false;
    mock.canOpenAdmin = false;
    mock.canLaunchPlatformAdmin = false;
    mock.impersonating = false;
  });

  afterEach(() => {
    cleanup();
    clearPlatformPaletteCommands();
  });

  it('publishes ERP screens, quick-create actions, and navigates via navigateToAppUrl', () => {
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </>,
    );
    const sales = commands.find((c) => c.label === 'Sales');
    expect(sales).toBeTruthy();
    sales!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith('/erp/sales');
  });

  it('makes every business rule and workflow a command that opens it', async () => {
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </>,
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
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith('/erp/workflow/logic-studio?new=tree');
  });

  it('includes Admin console and ERP platform for non-impersonating admins only', () => {
    mock.canOpenAdmin = true;
    mock.canLaunchPlatformAdmin = true;
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    const view = render(
      <>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </>,
    );
    const adminCmd = commands.find((c) => c.label === 'Admin console');
    const erpAdminCmd = commands.find((c) => c.label === 'ERP platform');
    expect(adminCmd).toBeTruthy();
    expect(erpAdminCmd).toBeTruthy();
    adminCmd!.run();
    erpAdminCmd!.run();
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith(getAdminUrl());
    expect(mock.navigateToAppUrl).toHaveBeenCalledWith(getAdminUrl('erp'));
    view.unmount();

    mock.impersonating = true;
    render(
      <>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </>,
    );
    expect(commands.find((c) => c.label === 'ERP platform')).toBeUndefined();
  });

  it('restricts guests to native Learn/Jobs screens and excludes /erp routes and admin items', () => {
    mock.isGuest = true;
    mock.canOpenAdmin = true;
    let commands: ReturnType<typeof usePlatformPaletteCommands> = [];
    render(
      <>
        <PlatformPaletteSync />
        <SnapshotProbe
          onCommands={(c) => {
            commands = c;
          }}
        />
      </>,
    );
    expect(commands.length).toBeGreaterThan(0);
    expect(commands.find((c) => c.label === 'Admin console')).toBeUndefined();
    expect(commands.find((c) => c.label === 'Open Animation Hub')).toBeUndefined();
    expect(commands.find((c) => c.label === 'Sales')).toBeUndefined();
    for (const cmd of commands) cmd.run();
    const opened = mock.navigateToAppUrl.mock.calls.map(([url]) => url as string);
    expect(opened).toContain('/jobs');
    expect(opened.filter(isErpOnlyHref)).toEqual([]);
  });
});
