/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { AwardIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule, RecordActionProps, RecordExtension } from '@linearbits/sdk';

const invalidate = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: invalidate,
  useErpResource: () => ({ data: undefined, error: null, loading: false, reload: vi.fn() }),
}));

import { RecordActions, RecordPanels, RecordTab, useRecordTabs } from './RecordExtensions';
import { ErpRegistryContext } from './registryContext';

const record = { id: 'c1', full_name: 'Ana Silva' };

function moduleWith(extensions: readonly RecordExtension[], id = 'loyalty'): PlatformModule {
  return {
    id,
    title: 'Loyalty',
    description: 'Points.',
    icon: AwardIcon,
    category: 'Customers',
    recordExtensions: extensions,
  };
}

const panel = (over: Partial<RecordExtension> = {}): RecordExtension =>
  ({
    id: 'points',
    slot: 'panel',
    entity: 'Customer',
    title: 'Loyalty',
    load: async () => ({
      default: ({ recordId }: { recordId: string }) => <p>{`points of ${recordId}`}</p>,
    }),
    ...over,
  }) as RecordExtension;

const tab = panel({ id: 'history', slot: 'tab', title: 'Points history' });

const action = panel({
  id: 'adjust',
  slot: 'action',
  title: 'Adjust points',
  load: async () => ({
    default: ({ onClose, onChanged }: RecordActionProps) => (
      <div role="dialog">
        <button
          type="button"
          tabIndex={0}
          onClick={() => {
            onChanged();
            onClose();
          }}
        >
          Give points
        </button>
      </div>
    ),
  }),
} as Partial<RecordExtension>);

function show(
  children: ReactNode,
  modules: readonly PlatformModule[],
  { on = ['loyalty'], can = () => true }: { on?: string[]; can?: (p?: string) => boolean } = {},
) {
  return render(
    <MemoryRouter>
      <ErpRegistryContext.Provider value={{ modules, enabledModules: new Set(on), can }}>
        {children}
      </ErpRegistryContext.Provider>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  invalidate.mockClear();
});

describe('record extensions', () => {
  it("shows another module's panel on the record it names, and on no other", async () => {
    show(<RecordPanels entity="Customer" record={record} />, [moduleWith([panel(), tab])]);
    expect(await screen.findByText('points of c1')).toBeTruthy();
    expect(screen.getByText('Loyalty')).toBeTruthy();
    expect(screen.queryByText('Points history')).toBeNull();
    cleanup();
    show(<RecordPanels entity="Vendor" record={record} />, [moduleWith([panel()])]);
    expect(screen.queryByText('Loyalty')).toBeNull();
  });

  it('shows nothing when the company has the module off or the viewer may not see it', () => {
    const modules = [moduleWith([panel({ permission: 'loyalty_accounts:view' }), action])];
    const page = (
      <>
        <RecordPanels entity="Customer" record={record} />
        <RecordActions entity="Customer" record={record} />
      </>
    );
    const off = show(page, modules, { on: ['customers'] });
    expect(off.container.textContent).toBe('');
    cleanup();
    show(page, modules, { can: (permission) => permission !== 'loyalty_accounts:view' });
    expect(screen.queryByText('Loyalty')).toBeNull();
    expect(screen.getByRole('button', { name: 'Adjust points' })).toBeTruthy();
  });

  it('keeps a panel that breaks inside its own section', async () => {
    const silence = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const broken = panel({
      id: 'broken',
      title: 'Broken',
      load: async () => ({
        default: () => {
          throw new Error('boom');
        },
      }),
    } as Partial<RecordExtension>);
    show(
      <>
        <p>the page</p>
        <RecordPanels entity="Customer" record={record} />
      </>,
      [moduleWith([broken, panel()])],
    );
    expect(await screen.findByText('points of c1')).toBeTruthy();
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByText('the page')).toBeTruthy();
    silence.mockRestore();
  });

  it('loads an action when pressed, closes it, and rereads the record after a change', async () => {
    const load = vi.fn(action.load as never);
    const onChanged = vi.fn();
    show(<RecordActions entity="Customer" record={record} onChanged={onChanged} />, [
      moduleWith([{ ...action, load } as unknown as RecordExtension]),
    ]);
    expect(load).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Adjust points' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Give points' }));
    expect(onChanged).toHaveBeenCalledOnce();
    expect(invalidate).toHaveBeenCalledWith('entity:Customer:');
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it("adds a tab under a value no page's own tab can have, and draws it when open", async () => {
    function Page({ open }: { readonly open: string }) {
      const tabs = useRecordTabs('Customer');
      return (
        <>
          <p>{tabs.map((t) => `${t.value}=${t.label}`).join(',')}</p>
          <RecordTab entity="Customer" record={record} tab={open} />
        </>
      );
    }
    show(<Page open="loyalty-history" />, [moduleWith([panel(), tab])]);
    expect(screen.getByText('loyalty-history=Points history')).toBeTruthy();
    expect(await screen.findByText('points of c1')).toBeTruthy();
    cleanup();
    show(<Page open="overview" />, [moduleWith([panel(), tab])]);
    expect(screen.queryByText('points of c1')).toBeNull();
  });

  it('folds an added tab into the panels of a page without tabs', async () => {
    show(<RecordPanels entity="Customer" record={record} tabs />, [moduleWith([tab])]);
    expect(screen.queryByText('points of c1')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Points history/ }));
    expect(await screen.findByText('points of c1')).toBeTruthy();
  });
});
