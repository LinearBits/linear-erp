// @vitest-environment happy-dom
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  STANDARD_ONBOARDING,
  summarizeChecklist,
  type ChecklistItem,
  type Person,
} from '../../lib/people';

const store = vi.hoisted(() => ({
  items: [] as ChecklistItem[],
  hold: null as Promise<void> | null,
}));

vi.mock('@erp-platform/api/client', () => ({
  createEntity: async (_entity: string, body: { readonly title: string }) => {
    await store.hold;
    store.items = [
      ...store.items,
      { id: `n${store.items.length}`, employeeId: 'e1', title: body.title, done: false },
    ];
    return {};
  },
  deleteEntity: (_entity: string, id: string) => {
    store.items = store.items.filter((item) => item.id !== id);
    return Promise.resolve({});
  },
  updateEntity: async (_entity: string, id: string, body: { title?: string; status?: string }) => {
    await store.hold;
    store.items = store.items.map((item) =>
      item.id === id
        ? {
            ...item,
            title: body.title ?? item.title,
            done: body.status ? body.status === 'completed' : item.done,
          }
        : item,
    );
    return {};
  },
}));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: () => undefined }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

import { Checklist } from './Checklist';

const person: Person = {
  id: 'e1',
  name: 'Bo Chen',
  title: 'Engineer',
  departmentId: 'd1',
  managerId: '',
  status: 'active',
  hireDate: '2026-11-01',
  email: '',
};

function Host({ readOnly = false }: { readonly readOnly?: boolean }) {
  const [items, setItems] = useState(store.items);
  return (
    <MemoryRouter>
      <Checklist
        entry={{ person, department: 'Engineering', items, progress: summarizeChecklist(items) }}
        companyId="c1"
        readOnly={readOnly}
        onChanged={() => setItems(store.items)}
      />
    </MemoryRouter>
  );
}

afterEach(() => {
  cleanup();
  store.items = [];
  store.hold = null;
});

function holdSaves(): () => Promise<void> {
  let release: () => void = () => undefined;
  store.hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  return async () => {
    await act(async () => {
      release();
      await store.hold;
    });
  };
}

describe('Checklist', () => {
  it('disables edits on stale checklists while retaining the progress and steps', () => {
    store.items = [{ id: 't1', employeeId: 'e1', title: 'Contract', done: false }];
    render(<Host readOnly />);
    expect(screen.getByText('Contract')).toBeTruthy();
    expect(screen.getByText('0 of 1 done')).toBeTruthy();
    expect(screen.getByRole('checkbox').hasAttribute('disabled')).toBe(true);
    expect(screen.queryByRole('button', { name: 'Add' })).toBeNull();
    expect(screen.getByText(/Refresh the roster and checklist/)).toBeTruthy();
  });

  it('filters by words and open steps, then renames without allowing duplicate titles', async () => {
    store.items = [
      { id: 'k1', employeeId: 'e1', title: 'Set up work email', done: true },
      { id: 'k2', employeeId: 'e1', title: 'Sign contract', done: false },
    ];
    render(<Host />);
    const search = screen.getByRole('searchbox', { name: 'Find a checklist step' });
    fireEvent.change(search, { target: { value: 'éMAIL work' } });
    expect(screen.queryByRole('checkbox', { name: 'Sign contract' })).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Hide completed' }));
    expect(screen.getByText('No matching steps')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.click(screen.getByRole('button', { name: 'Rename Sign contract' }));
    const title = screen.getByRole('textbox', { name: 'Checklist step title' });
    fireEvent.change(title, { target: { value: 'set up   work email' } });
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toHaveProperty('disabled', true);
    fireEvent.change(title, { target: { value: ' Sign updated contract ' } });
    await act(async () => fireEvent.click(save));
    expect(screen.getByRole('checkbox', { name: 'Sign updated contract' })).toBeTruthy();
    expect(screen.getByText('1 of 2 done')).toBeTruthy();
  });

  it('keeps focus in the checklist when a removed step takes its button along', async () => {
    store.items = [
      { id: 'k1', employeeId: 'e1', title: 'Set up work email', done: true },
      { id: 'k2', employeeId: 'e1', title: 'Sign contract', done: false },
    ];
    render(<Host />);
    const remove = screen.getByRole('button', { name: 'Remove Sign contract' });
    remove.focus();
    fireEvent.click(remove);
    const confirm = screen.getByRole('alertdialog', { name: 'Remove this step?' });
    await act(async () => {
      fireEvent.click(within(confirm).getByRole('button', { name: 'Remove step' }));
    });
    expect(screen.queryByRole('checkbox', { name: 'Sign contract' })).toBeNull();
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('checkbox', { name: 'Set up work email' }),
      ),
    );
  });

  it('moves focus to the next standard step once the picked one is added', async () => {
    render(<Host />);
    const first = STANDARD_ONBOARDING[0] ?? '';
    const second = STANDARD_ONBOARDING[1] ?? '';
    const add = screen.getByRole('button', { name: first });
    add.focus();
    await act(async () => {
      fireEvent.click(add);
    });
    expect(screen.queryByRole('button', { name: first })).toBeNull();
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: second })),
    );
  });

  it('keeps a picked standard step focusable while it saves, without a spinner on Add all', async () => {
    render(<Host />);
    const first = STANDARD_ONBOARDING[0] ?? '';
    const second = STANDARD_ONBOARDING[1] ?? '';
    const step = screen.getByRole('button', { name: first });
    step.focus();
    const release = holdSaves();
    act(() => {
      fireEvent.click(step);
    });
    expect(step.hasAttribute('disabled')).toBe(false);
    expect(step.getAttribute('aria-disabled')).toBe('true');
    expect(step.getAttribute('aria-busy')).toBe('true');
    expect(screen.getByRole('button', { name: second }).hasAttribute('disabled')).toBe(true);
    const addAll = screen.getByRole('button', { name: /^Add all/ });
    expect(addAll.getAttribute('aria-busy')).not.toBe('true');
    expect(addAll.hasAttribute('disabled')).toBe(true);
    expect(document.activeElement).toBe(step);
    await release();
    expect(screen.queryByRole('button', { name: first })).toBeNull();
  });

  it('keeps the step being ticked focusable while it saves', async () => {
    store.items = [
      { id: 'k1', employeeId: 'e1', title: 'Set up work email', done: false },
      { id: 'k2', employeeId: 'e1', title: 'Sign contract', done: false },
    ];
    render(<Host />);
    const tick = screen.getByRole('checkbox', { name: 'Set up work email' });
    tick.focus();
    const release = holdSaves();
    act(() => {
      fireEvent.click(tick);
    });
    expect(tick.hasAttribute('disabled')).toBe(false);
    expect(tick.getAttribute('aria-disabled')).toBe('true');
    expect(tick.getAttribute('aria-busy')).toBe('true');
    expect(screen.getByRole('checkbox', { name: 'Sign contract' }).hasAttribute('disabled')).toBe(
      true,
    );
    expect(document.activeElement).toBe(tick);
    await release();
    expect(tick.hasAttribute('aria-disabled')).toBe(false);
    expect(document.activeElement).toBe(tick);
  });

  it('keeps a clicked Add in focus while it saves, then returns to the empty box', async () => {
    render(<Host />);
    const box = screen.getByRole('textbox', { name: 'New checklist item' });
    fireEvent.change(box, { target: { value: 'Order a laptop' } });
    const add = screen.getByRole('button', { name: 'Add' });
    add.focus();
    const release = holdSaves();
    act(() => {
      fireEvent.submit(add.closest('form') as HTMLFormElement);
    });
    expect(add.hasAttribute('disabled')).toBe(false);
    expect(add.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(add);
    await release();
    expect(screen.getByRole('checkbox', { name: 'Order a laptop' })).toBeTruthy();
    expect(add.hasAttribute('disabled')).toBe(true);
    await waitFor(() => expect(document.activeElement).toBe(box));
  });

  it('switches role onboarding packs and adds role-specific steps in one click', async () => {
    render(<Host />);
    fireEvent.click(screen.getByRole('button', { name: 'POS cashier' }));
    expect(screen.getByText('POS cashier template')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Add all 4' }));
    });
    expect(
      screen.getByRole('checkbox', { name: 'Issue employee badge & set till PIN' }),
    ).toBeTruthy();
  });
});
