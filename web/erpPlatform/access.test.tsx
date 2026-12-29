/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('./api/platformApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./api/platformApi')>()),
  fetchPlatformSystemHealth: vi.fn().mockResolvedValue({ database: 'ok', jobs: [] }),
  fetchPlatformMetricsSummary: vi.fn().mockResolvedValue(null),
  fetchPlatformLogLevel: vi.fn().mockResolvedValue({ level: 'info' }),
  fetchObservabilityInsights: vi.fn().mockResolvedValue({}),
  fetchPlatformDlq: vi.fn().mockResolvedValue([
    { id: 'one', topic: 'First event' },
    { id: 'two', topic: 'Second event' },
  ]),
  replayPlatformDlqEntry: vi.fn(),
}));

import { replayPlatformDlqEntry } from './api/platformApi';
import {
  ERP_PLATFORM_MANAGE_HINT,
  ERP_PLATFORM_OWNER_HINT,
  ErpPlatformAccessProvider,
  isPlatformEntityName,
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { ErpPlatformConsole } from './ErpPlatformConsole';

afterEach(cleanup);

function Probe() {
  return <output>{useErpPlatformCanManage() ? 'manage' : 'view'}</output>;
}

describe('ERP platform access', () => {
  it('reads as view-only unless a console grants manage access', () => {
    render(<Probe />);
    expect(screen.getByText('view')).toBeTruthy();
    cleanup();
    render(
      <ErpPlatformAccessProvider canManage>
        <Probe />
      </ErpPlatformAccessProvider>,
    );
    expect(screen.getByText('manage')).toBeTruthy();
  });

  it('keeps owner-only operations away from manage delegates', () => {
    function OwnerProbe() {
      return <output>{useErpPlatformIsOwner() ? 'owner' : 'delegate'}</output>;
    }
    render(
      <ErpPlatformAccessProvider canManage>
        <OwnerProbe />
      </ErpPlatformAccessProvider>,
    );
    expect(screen.getByText('delegate')).toBeTruthy();
    expect(ownerControl(false)).toEqual({ disabled: true, title: ERP_PLATFORM_OWNER_HINT });
    expect(ownerControl(true)).toEqual({ disabled: false, title: undefined });
    expect(isPlatformEntityName('PlatformPlan')).toBe(true);
    expect(isPlatformEntityName('Customer')).toBe(false);
  });

  it('locks a control with the reason, or only while busy for managers', () => {
    expect(manageControl(false)).toEqual({ disabled: true, title: ERP_PLATFORM_MANAGE_HINT });
    expect(manageControl(true)).toEqual({ disabled: false, title: undefined });
    expect(manageControl(true, true)).toEqual({ disabled: true, title: undefined });
  });

  it('opens the console read-only when no access is passed', async () => {
    render(<ErpPlatformConsole tab="health" />);
    expect(screen.getByText('Read-only ERP Platform access (erp-platform: view)')).toBeTruthy();
    const debug = (await screen.findByRole('button', { name: 'Debug' })) as HTMLButtonElement;
    expect(debug.disabled).toBe(true);
    expect(debug.title).toBe(ERP_PLATFORM_MANAGE_HINT);
  });
});

it('keeps each DLQ entry disabled until its own replay settles', async () => {
  let resolveFirst!: () => void;
  let resolveSecond!: () => void;
  vi.mocked(replayPlatformDlqEntry)
    .mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveFirst = resolve;
      }),
    )
    .mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveSecond = resolve;
      }),
    );
  render(<ErpPlatformConsole tab="dlq" canManage />);
  const [first, second] = (await screen.findAllByRole('button', {
    name: 'Replay',
  })) as HTMLButtonElement[];

  fireEvent.click(first!);
  fireEvent.click(second!);
  expect(replayPlatformDlqEntry).toHaveBeenCalledWith('one');
  expect(replayPlatformDlqEntry).toHaveBeenCalledWith('two');
  expect(first?.disabled).toBe(true);
  expect(second?.disabled).toBe(true);

  await act(async () => resolveSecond());
  expect(first?.disabled).toBe(true);
  expect(second?.disabled).toBe(false);

  await act(async () => resolveFirst());
  expect(first?.disabled).toBe(false);
});
