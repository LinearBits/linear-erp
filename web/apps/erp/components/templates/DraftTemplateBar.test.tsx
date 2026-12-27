// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';
import type { RecordValues } from '@erp/kit/recordTemplates';
import { DraftTemplateBar, type DraftTemplate } from './DraftTemplateBar';

vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map([['c1', 'Northwind']]) }));
const session = vi.hoisted(() => ({ company: { id: 'nile', currency: 'USD' } }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCompany: () => session.company }));

const BUILT_IN: readonly DraftTemplate[] = [
  { id: 'rush', title: 'Rush', description: 'Two days', payload: { kind: 'order', note: 'Fast' } },
  { id: 'rent', title: 'Rent', payload: { kind: 'invoice', note: 'Monthly' } },
];
const describeValues = (
  values: RecordValues,
  { refLabels }: { readonly refLabels: ReadonlyMap<string, string> },
) =>
  (['note', 'customer'] as const).flatMap((key) =>
    values[key]
      ? {
          key,
          label: key === 'note' ? 'Note' : 'Customer',
          display: refLabels.get(String(values[key])) ?? String(values[key]),
          keep: key === 'note',
          value: values[key],
        }
      : [],
  );
const library = () => templateLibrary('erp', 'draft-test');

function open(props: Partial<Parameters<typeof DraftTemplateBar>[0]> = {}) {
  const onPick = vi.fn();
  const onReplaceKept = vi.fn();
  const submit = vi.fn((event: { preventDefault: () => void }) => event.preventDefault());
  render(
    <form onSubmit={submit}>
      <DraftTemplateBar
        surface="draft-test"
        noun="order"
        builtIn={BUILT_IN}
        describe={describeValues}
        elsewhere={({ customer: _customer, ...values }) => (values['note'] ? values : null)}
        current={{ note: 'Call first', customer: 'c1' }}
        fixed={{ kind: 'order' }}
        activeId={null}
        kept={[]}
        onPick={onPick}
        onReplaceKept={onReplaceKept}
        {...props}
      />
    </form>,
  );
  return { onPick, onReplaceKept, submit };
}

beforeEach(() => {
  session.company = { id: 'nile', currency: 'USD' };
  localStorage.clear();
  resetTemplateLibrariesForTests();
});
afterEach(cleanup);

describe('templates of a page that writes a document', () => {
  it('keeps the page as a template without the customer, and without sending the page', () => {
    const { submit } = open();
    fireEvent.click(screen.getByRole('button', { name: 'Save as template (whole order)' }));
    const dialog = screen.getByRole('dialog', { name: 'Save as template' });
    expect(within(dialog).getByText('Northwind')).toBeTruthy();
    expect(
      within(dialog).getByRole<HTMLInputElement>('checkbox', { name: /Customer/ }).checked,
    ).toBe(false);
    fireEvent.change(within(dialog).getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Usual' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save template' }));
    expect(submit).not.toHaveBeenCalled();
    expect(library().getState().items).toMatchObject([
      { title: 'Usual', payload: { kind: 'order', note: 'Call first' } },
    ]);
    expect(library().getState().items[0]?.payload).not.toHaveProperty('customer');
    expect(screen.getByRole('button', { name: 'Usual' })).toBeTruthy();
  });

  it('shows near ones as buttons, the rest in the list, and none that cannot be used', () => {
    library().save({ title: 'Quote', payload: { kind: 'quote', note: 'x' } });
    const { onPick } = open({
      usable: (item) => item.payload['kind'] !== 'quote',
      near: (item) => item.payload['kind'] === 'order',
    });
    const region = screen.getByRole('region', { name: 'Templates' });
    expect(within(region).queryByRole('button', { name: 'Rent' })).toBeNull();
    fireEvent.click(within(region).getByRole('button', { name: 'See all 2' }));
    const sheet = screen.getByRole('dialog', { name: 'Templates' });
    expect(within(sheet).queryByText('Quote')).toBeNull();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Rent' }));
    expect(onPick.mock.lastCall?.[0]).toMatchObject({ id: 'rent' });
    expect(library().getState().used).toHaveProperty('rent');
  });

  it('takes the picked template off again, and says what stayed as typed', () => {
    const { onPick, onReplaceKept } = open({ activeId: 'rush', kept: ['Note', 'Terms'] });
    expect(screen.getByRole('status').textContent).toContain(
      'Kept what you typed in Note and Terms.',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Use the template’s instead' }));
    expect(onReplaceKept).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole('button', { name: 'Rush' }));
    expect(onPick).toHaveBeenLastCalledWith(null);
  });

  it('renames an own template and keeps what kind of document it is', () => {
    const saved = library().save({ title: 'Usual', payload: { kind: 'order', note: 'Old' } });
    open();
    fireEvent.click(screen.getByRole('button', { name: 'Manage' }));
    fireEvent.click(screen.getByRole('button', { name: 'Edit Usual' }));
    const name = screen.getByRole<HTMLInputElement>('textbox', { name: /^Name/ });
    fireEvent.change(name, { target: { value: 'Weekly' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save template' }));
    expect(library().getState().items).toMatchObject([
      { id: saved.id, title: 'Weekly', payload: { kind: 'order', note: 'Old' } },
    ]);
  });

  it('leaves the records of one company out in another, and loses nothing there', () => {
    open();
    fireEvent.click(screen.getByRole('button', { name: 'Save as template (whole order)' }));
    fireEvent.change(screen.getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Usual' },
    });
    fireEvent.click(screen.getByRole('checkbox', { name: /Customer/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Save template' }));
    const full = { '@company': 'nile', kind: 'order', note: 'Call first', customer: 'c1' };
    expect(library().getState().items[0]?.payload).toEqual(full);
    library().save({ title: 'One customer', payload: { '@company': 'nile', customer: 'c1' } });
    cleanup();

    session.company = { id: 'delta', currency: 'EUR' };
    const { onPick } = open({ current: null });
    expect(screen.queryByRole('button', { name: 'One customer' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Usual' }));
    expect(onPick.mock.lastCall?.[0]).toMatchObject({
      title: 'Usual',
      description:
        'Saved in another company, so the records and amounts of that company are left out.',
    });
    expect((onPick.mock.lastCall?.[0] as DraftTemplate).payload).toEqual({
      kind: 'order',
      note: 'Call first',
    });

    fireEvent.click(screen.getByRole('button', { name: 'Manage' }));
    fireEvent.click(screen.getByRole('button', { name: 'Edit Usual' }));
    fireEvent.change(screen.getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Weekly' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save template' }));
    expect(
      library()
        .getState()
        .items.find((item) => item.title === 'Weekly')?.payload,
    ).toEqual(full);
    cleanup();

    session.company = { id: 'nile', currency: 'USD' };
    const home = open({ current: null });
    fireEvent.click(screen.getByRole('button', { name: 'Weekly' }));
    expect(home.onPick.mock.lastCall?.[0]).toMatchObject({ payload: full });
  });

  it('only offers to save on a document that takes no template', () => {
    open({ pickable: false });
    expect(screen.queryByRole('region', { name: 'Templates' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Save as template (whole order)' })).toBeTruthy();
    cleanup();
    open({ pickable: false, current: null });
    expect(screen.queryByRole('button', { name: /^Save as template/ })).toBeNull();
  });
});
