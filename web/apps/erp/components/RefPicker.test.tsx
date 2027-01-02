// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { registerRefSource } from '@erp/kit/refSources';
import { EntityForm } from './EntityForm';
import { placeResults, RefPicker } from './RefPicker';
import { ErpRegistryContext } from './registryContext';

vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(async (_entity: string, { q = '' }: { readonly q?: string } = {}) => ({
    items: q
      ? [{ id: 'c-3', name: 'Zeta Foods' }].filter((r) => r.name.toLowerCase().includes(q))
      : [
          { id: 'c-1', name: 'Nile Coffee' },
          { id: 'c-2', name: 'Delta Tea' },
        ],
  })),
  fetchEntitiesById: vi.fn(async () => []),
  fetchErpBootstrap: vi.fn(async () => null),
}));

const rect = (top: number, left = 40, width = 200, height = 32) =>
  ({ top, left, width, height, bottom: top + height, right: left + width }) as DOMRect;

describe('placeResults', () => {
  it('opens under the field when there is room', () => {
    expect(placeResults(rect(100), 800)).toEqual({
      left: 40,
      width: 200,
      top: 136,
      bottom: null,
      maxHeight: 256,
    });
  });

  it('opens upward near the bottom of the viewport, capped to the room above', () => {
    const at = placeResults(rect(700), 800);
    expect(at.top).toBeNull();
    expect(at.bottom).toBe(104);
    expect(at.maxHeight).toBe(256);
    expect(placeResults(rect(150, 0, 100, 32), 230).maxHeight).toBe(142);
  });

  it('opens upward above an on-screen keyboard, measured from the layout viewport', () => {
    const at = placeResults(rect(400), 480, 800);
    expect(at.top).toBeNull();
    expect(at.bottom).toBe(404);
  });
});

function Harness({ onChange }: { readonly onChange: (id: string) => void }) {
  return <RefPicker entity="Customer" name="customer_id" value="" onChange={onChange} />;
}

async function openResults() {
  fireEvent.focus(screen.getByRole('combobox', { name: 'customer' }));
  return screen.findByRole('option', { name: 'Nile Coffee' });
}

beforeEach(() => {
  resetErpResourcesForTests();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('RefPicker results without the Popover API', () => {
  it('falls back to the inline dropdown and still picks a record', async () => {
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    const option = await openResults();
    const panel = screen.getByRole('listbox').parentElement;
    expect(panel?.hasAttribute('popover')).toBe(false);
    expect(panel?.className).toContain('absolute');
    fireEvent.click(option);
    expect(onChange).toHaveBeenCalledWith('c-1');
  });

  it('submits the record id under its name, not the label shown', () => {
    const { container } = render(
      <RefPicker entity="Customer" name="customer_id" value="c-9" onChange={vi.fn()} />,
    );
    const hidden = container.querySelector<HTMLInputElement>('input[type="hidden"]');
    expect(hidden?.name).toBe('customer_id');
    expect(hidden?.value).toBe('c-9');
    expect(screen.getByRole('combobox').getAttribute('name')).toBeNull();
    expect(screen.getByRole('combobox').getAttribute('autocomplete')).toBe('off');
  });
});

describe('RefPicker requests', () => {
  it('reads picker summary columns, and asks for no count of the matches', async () => {
    vi.mocked(listEntities).mockClear();
    render(<Harness onChange={vi.fn()} />);
    await openResults();
    expect(listEntities).toHaveBeenCalledTimes(1);
    expect(vi.mocked(listEntities).mock.calls[0]?.[1]).toMatchObject({
      countMode: 'pending',
      fields: [
        'full_name',
        'email',
        'phone',
        'customer_number',
        'account_balance',
        'store_credit_balance',
        'status',
      ],
    });
    cleanup();
    vi.mocked(fetchEntitiesById).mockClear();
    render(<RefPicker entity="Customer" name="customer_id" value="c-7" onChange={vi.fn()} />);
    await waitFor(() => expect(fetchEntitiesById).toHaveBeenCalledTimes(1));
    expect(vi.mocked(fetchEntitiesById).mock.calls[0]?.[3]).toEqual([
      'full_name',
      'email',
      'customer_number',
    ]);
  });

  it('renders far-right owed balance metadata and inline SVG edit button when permitted', async () => {
    vi.mocked(listEntities).mockResolvedValueOnce({
      items: [
        {
          id: 'c-owed',
          full_name: 'QA Credit Customer',
          phone: '01099998888',
          account_balance: 250,
          store_credit_balance: 0,
          status: 'vip',
        },
      ],
      total: 1,
      hasMore: false,
    });
    const customerModule = {
      id: 'customers',
      entities: [
        {
          id: 'directory',
          entity: 'Customer',
          title: 'Customers',
          noun: 'Customer',
          resource: 'customers',
          allowEdit: true,
          fields: [{ key: 'full_name', label: 'Name', type: 'text', required: true }],
        },
      ],
    } as unknown as PlatformModule;
    render(
      <ErpRegistryContext.Provider
        value={{
          modules: [customerModule],
          enabledModules: undefined,
          can: (perm) => perm === 'customers:edit',
        }}
      >
        <Harness onChange={vi.fn()} />
      </ErpRegistryContext.Provider>,
    );
    fireEvent.focus(screen.getByRole('combobox', { name: 'customer' }));
    expect(await screen.findByText(/Owes .*250/)).toBeTruthy();
    expect(screen.getByText('VIP')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Edit QA Credit Customer' })).toBeTruthy();
  });

  it('matches on every field its lists are searched by, and on the label', async () => {
    vi.mocked(listEntities).mockClear();
    const lists = (id: string, searchFields: readonly string[]) => ({
      id,
      entities: [{ entity: 'Customer', fields: [], searchFields }],
    });
    render(
      <ErpRegistryContext.Provider
        value={{
          modules: [
            lists('a', ['customer_number', 'full_name']),
            lists('b', ['full_name', 'tax_id']),
          ] as unknown as readonly PlatformModule[],
          enabledModules: undefined,
          can: () => false,
        }}
      >
        <Harness onChange={vi.fn()} />
      </ErpRegistryContext.Provider>,
    );
    await openResults();
    expect(vi.mocked(listEntities).mock.calls[0]?.[1]).toMatchObject({
      searchFields: ['customer_number', 'full_name', 'tax_id', 'email'],
    });
  });
});

describe('RefPicker keyboard', () => {
  it('picks a match for the typed text when Enter beats the search debounce', async () => {
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    await openResults();
    const input = screen.getByRole('combobox');
    expect(input.getAttribute('aria-activedescendant')).not.toBeNull();
    fireEvent.change(input, { target: { value: 'zeta' } });
    expect(input.getAttribute('aria-activedescendant')).toBeNull();
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onChange).not.toHaveBeenCalled();
    await waitFor(() => expect(onChange).toHaveBeenCalledWith('c-3'));
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it('forgets a pending Enter once Escape closes the results, so a refocus picks nothing', async () => {
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    await openResults();
    const input = screen.getByRole('combobox');
    fireEvent.change(input, { target: { value: 'zeta' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    fireEvent.keyDown(input, { key: 'Escape' });
    fireEvent.blur(input);
    await new Promise((resolve) => setTimeout(resolve, 150));
    fireEvent.focus(input);
    await screen.findByRole('option', { name: 'Nile Coffee' });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(onChange).not.toHaveBeenCalled();
  });

  it('keeps focus in the field after Clear', () => {
    function Controlled() {
      const [value, setValue] = useState('c-1');
      return <RefPicker entity="Customer" name="customer_id" value={value} onChange={setValue} />;
    }
    render(<Controlled />);
    const clear = screen.getByRole('button', { name: 'Clear customer' });
    clear.focus();
    fireEvent.click(clear);
    expect(screen.queryByRole('button', { name: 'Clear customer' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('combobox'));
  });
});

describe('RefPicker results in the top layer', () => {
  const show = vi.fn();
  const hide = vi.fn();

  beforeEach(() => {
    show.mockReset();
    hide.mockReset();
    Object.assign(HTMLElement.prototype, { showPopover: show, hidePopover: hide });
    vi.spyOn(window, 'innerHeight', 'get').mockReturnValue(800);
  });

  afterEach(() => {
    const proto = HTMLElement.prototype as unknown as Record<string, unknown>;
    delete proto['showPopover'];
    delete proto['hidePopover'];
  });

  it('shows the results as a popover pinned under the field, inside the DOM tree', async () => {
    const onChange = vi.fn();
    const { container } = render(<Harness onChange={onChange} />);
    vi.spyOn(screen.getByRole('combobox'), 'getBoundingClientRect').mockReturnValue(rect(100));
    const option = await openResults();
    const panel = screen.getByRole('listbox').parentElement as HTMLElement;

    expect(panel.getAttribute('popover')).toBe('manual');
    expect(container.contains(panel)).toBe(true);
    expect(show).toHaveBeenCalled();
    expect(panel.style.position).toBe('fixed');
    expect(panel.style.top).toBe('136px');
    expect(panel.style.left).toBe('40px');
    expect(panel.style.width).toBe('200px');

    fireEvent.click(option);
    expect(onChange).toHaveBeenCalledWith('c-1');
  });

  it('follows the field when an ancestor scrolls, flipping upward near the bottom', async () => {
    render(<Harness onChange={vi.fn()} />);
    const input = screen.getByRole('combobox');
    const box = vi.spyOn(input, 'getBoundingClientRect').mockReturnValue(rect(100));
    await openResults();
    const panel = screen.getByRole('listbox').parentElement as HTMLElement;

    const frames: FrameRequestCallback[] = [];
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      frames.push(cb);
      return frames.length;
    });
    box.mockReturnValue(rect(700));
    fireEvent.scroll(document.body);
    frames.forEach((cb) => cb(0));
    expect(panel.style.top).toBe('auto');
    expect(panel.style.bottom).toBe('104px');
  });

  it('closes once the field scrolls out of view, and hides the popover', async () => {
    render(<Harness onChange={vi.fn()} />);
    const input = screen.getByRole('combobox');
    const box = vi.spyOn(input, 'getBoundingClientRect').mockReturnValue(rect(100));
    await openResults();

    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      cb(0);
      return 1;
    });
    box.mockReturnValue(rect(-200));
    fireEvent.scroll(document.body);
    expect(screen.queryByRole('listbox')).toBeNull();
    expect(input.getAttribute('aria-expanded')).toBe('false');
    expect(hide).toHaveBeenCalled();
  });

  it('closes on Escape without leaving a popover behind', async () => {
    render(<Harness onChange={vi.fn()} />);
    vi.spyOn(screen.getByRole('combobox'), 'getBoundingClientRect').mockReturnValue(rect(100));
    await openResults();
    fireEvent.keyDown(screen.getByRole('combobox'), { key: 'Escape' });
    expect(screen.queryByRole('listbox')).toBeNull();
    expect(hide).toHaveBeenCalled();
  });
});

describe('RefPicker as the page finder', () => {
  it('takes focus on "/" and hands its input to an outer ref', () => {
    let outer: HTMLInputElement | null = null;
    render(
      <RefPicker
        entity="Customer"
        name="customer_id"
        value=""
        onChange={vi.fn()}
        slashFocus
        inputRef={(node) => {
          outer = node;
        }}
      />,
    );
    const input = screen.getByRole('combobox', { name: 'customer' });
    expect(outer).toBe(input);
    expect(input.getAttribute('aria-keyshortcuts')).toBe('/');
    fireEvent.keyDown(document.body, { key: '/' });
    expect(document.activeElement).toBe(input);
  });
});

describe('RefPicker through a registered source', () => {
  it('searches and labels through the source, never the entity API', async () => {
    const search = vi.fn(async (query: string) =>
      [
        { id: 'u2', name: 'Omar Said' },
        { id: 'u3', name: 'Nadia Farouk' },
      ].filter((m) => m.name.toLowerCase().includes(query)),
    );
    const byIds = vi.fn(async (ids: readonly string[]) =>
      ids.includes('u3') ? [{ id: 'u3', name: 'Nadia Farouk' }] : [],
    );
    const runtime = createAppRuntime();
    registerRefSource('TestMember', { search, byIds }, runtime);
    const onChange = vi.fn();
    const { rerender } = render(
      <RuntimeProvider runtime={runtime}>
        <RefPicker
          entity="TestMember"
          name="assigned_to"
          label="Assign to"
          value=""
          onChange={onChange}
        />
      </RuntimeProvider>,
    );
    fireEvent.focus(screen.getByRole('combobox', { name: 'Assign to' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Omar Said' }));
    expect(onChange).toHaveBeenCalledWith('u2');
    expect(search).toHaveBeenCalledWith('', 8, expect.any(AbortSignal));

    rerender(
      <RuntimeProvider runtime={runtime}>
        <RefPicker
          entity="TestMember"
          name="assigned_to"
          label="Assign to"
          value="u3"
          onChange={onChange}
        />
      </RuntimeProvider>,
    );
    await waitFor(() =>
      expect(screen.getByRole<HTMLInputElement>('combobox', { name: 'Assign to' }).value).toBe(
        'Nadia Farouk',
      ),
    );
    expect(byIds).toHaveBeenCalledWith(['u3'], expect.any(AbortSignal));
    expect(listEntities).not.toHaveBeenCalledWith('TestMember', expect.anything());
    expect(fetchEntitiesById).not.toHaveBeenCalledWith(
      'TestMember',
      expect.anything(),
      expect.anything(),
    );
  });
});

describe('a picker that fills itself in', () => {
  it('leaves a new form unedited until the viewer changes something', async () => {
    vi.mocked(listEntities).mockResolvedValue({
      items: [{ id: 'w-1', name: 'Main', is_default: true }],
    } as unknown as Awaited<ReturnType<typeof listEntities>>);
    const dirty = vi.fn();
    const submit = vi.fn();
    render(
      <EntityForm
        formId="shelf"
        record={null}
        onSubmit={submit}
        onDirtyChange={dirty}
        surface={{
          id: 'shelves',
          entity: 'Shelf',
          title: 'Shelves',
          noun: 'Shelf',
          resource: 'shelves',
          fields: [
            { key: 'name', label: 'Name', type: 'text' },
            {
              key: 'warehouse_id',
              label: 'Warehouse',
              type: 'ref',
              refEntity: 'Warehouse',
              autoSelect: 'default',
            },
          ],
        }}
      />,
    );
    await waitFor(() =>
      expect(document.querySelector<HTMLInputElement>('input[name="warehouse_id"]')?.value).toBe(
        'w-1',
      ),
    );
    expect(dirty).toHaveBeenLastCalledWith(false);
    expect(screen.queryByRole('button', { name: 'Reset Warehouse' })).toBeNull();
    fireEvent.submit(document.getElementById('shelf')!);
    expect(submit).toHaveBeenCalledWith(expect.objectContaining({ warehouse_id: 'w-1' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'A1' } });
    expect(dirty).toHaveBeenLastCalledWith(true);
  });
});

describe('the offer to create a record', () => {
  const variants = {
    id: 'inventory',
    backendModules: ['inventory'],
    entities: [
      {
        id: 'variants',
        entity: 'ProductVariant',
        title: 'Variants',
        noun: 'Variant',
        resource: 'productvariants',
        allowCreate: true,
        fields: [
          { key: 'name', label: 'Name', type: 'text', required: true },
          {
            key: 'product_id',
            label: 'Product',
            type: 'ref',
            refEntity: 'Product',
            required: true,
          },
        ],
      },
    ],
  } as unknown as PlatformModule;
  const offer = async (filter?: Readonly<Record<string, string>>) => {
    const view = render(
      <ErpRegistryContext.Provider
        value={{ modules: [variants], enabledModules: undefined, can: () => true }}
      >
        <RefPicker
          entity="ProductVariant"
          filter={filter}
          name="product_variant_id"
          value=""
          onChange={vi.fn()}
        />
      </ErpRegistryContext.Provider>,
    );
    fireEvent.focus(screen.getByRole('combobox'));
    await screen.findByRole('listbox');
    await waitFor(() => expect(screen.getAllByRole('option').length).toBeGreaterThan(0));
    const shown = screen.queryByRole('button', { name: /^New / }) !== null;
    view.unmount();
    return shown;
  };

  it('is made only when the short form can fill every required field', async () => {
    expect(await offer()).toBe(false);
    expect(await offer({ product_id: '' })).toBe(false);
    expect(await offer({ product_id: 'p-1' })).toBe(true);
  });
});
