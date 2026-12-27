// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { EntityForm } from './EntityForm';

const open = vi.hoisted(() => ({ company: undefined as string | undefined }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCompany: () => (open.company ? { id: open.company, name: '', isDefault: true } : undefined),
}));
vi.mock('./RefPicker', () => ({
  RefPicker: ({ label, value }: { label: string; value: string }) => (
    <input aria-label={label} readOnly value={value} />
  ),
}));

const surface: ErpEntitySurface = {
  id: 'products',
  title: 'Products',
  noun: 'Product',
  entity: 'Product',
  resource: 'products',
  titleField: 'name',
  presets: [
    {
      id: 'service',
      label: 'Service',
      category: 'Services',
      values: { unit: 'hr', taxable: true },
    },
    { id: 'goods', label: 'Goods', category: 'Goods', values: { unit: 'pc', brand: 'Own' } },
  ],
  fields: [
    { key: 'name', label: 'Name', type: 'text', required: true },
    { key: 'unit', label: 'Unit', type: 'text' },
    { key: 'brand', label: 'Brand', type: 'text' },
    { key: 'taxable', label: 'Taxable', type: 'boolean' },
  ],
};

const field = (name: string) => screen.getByRole<HTMLInputElement>('textbox', { name });
const type = (name: string, value: string) => fireEvent.change(field(name), { target: { value } });
const library = () => templateLibrary('erp', 'entity:Product');

beforeEach(() => {
  localStorage.clear();
  resetTemplateLibrariesForTests();
  open.company = undefined;
});
afterEach(cleanup);

describe('templates on a create form', () => {
  it('fills the form, keeps what was typed and offers the template’s value', () => {
    render(<EntityForm formId="f" surface={surface} record={null} onSubmit={vi.fn()} />);
    type('Name', 'Fitting');
    type('Unit', 'day');
    fireEvent.click(screen.getByRole('button', { name: 'Service' }));
    expect([field('Name').value, field('Unit').value]).toEqual(['Fitting', 'day']);
    expect(screen.getByRole('status').textContent).toContain('Kept what you typed in Unit.');

    fireEvent.click(screen.getByRole('button', { name: 'Use the template’s instead' }));
    expect(field('Unit').value).toBe('hr');

    fireEvent.click(screen.getByRole('button', { name: 'Goods' }));
    expect([field('Name').value, field('Unit').value, field('Brand').value]).toEqual([
      'Fitting',
      'pc',
      'Own',
    ]);
    fireEvent.click(screen.getByRole('button', { name: 'Goods' }));
    expect([field('Name').value, field('Unit').value]).toEqual(['Fitting', '']);
  });

  it('saves the filled-in form as a template without sending the form', async () => {
    const submit = vi.fn();
    render(<EntityForm formId="f" surface={surface} record={null} onSubmit={submit} />);
    expect(screen.queryByRole('button', { name: 'Save as template' })).toBeNull();
    type('Name', 'Site visit');
    type('Unit', 'visit');
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));

    const dialog = await screen.findByRole('dialog', { name: 'Save as template' });
    expect(within(dialog).getByRole<HTMLInputElement>('checkbox', { name: /Name/ }).checked).toBe(
      false,
    );
    fireEvent.change(within(dialog).getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Visit' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save template' }));

    expect(submit).not.toHaveBeenCalled();
    expect(library().getState().items).toMatchObject([
      { title: 'Visit', payload: { unit: 'visit' } },
    ]);
    expect(screen.getByRole('button', { name: 'Visit' })).toBeTruthy();
  });

  it('puts own and starred templates first and lists all of them in the gallery', async () => {
    library().save({ title: 'My usual', payload: { unit: 'box' } });
    library().setStar('goods', true);
    render(<EntityForm formId="f" surface={surface} record={null} onSubmit={vi.fn()} />);
    const region = screen.getByRole('region', { name: 'Templates' });
    expect(
      within(region)
        .getAllByRole('button', { pressed: false })
        .map((button) => button.textContent),
    ).toEqual(['Goods', 'My usual', 'Service']);

    fireEvent.click(within(region).getByRole('button', { name: 'Manage' }));
    const sheet = screen.getByRole('dialog', { name: 'Product templates' });
    fireEvent.click(await within(sheet).findByRole('button', { name: 'My usual' }));
    expect(field('Unit').value).toBe('box');
    expect(library().getState().used).toHaveProperty(library().getState().items[0]!.id);
  });

  it('reads presets from their own chunk, and works without them when that fails', async () => {
    const { presets, ...bare } = surface;
    const loadPresets = vi.fn(async () => presets!);
    render(
      <EntityForm formId="f" surface={{ ...bare, loadPresets }} record={null} onSubmit={vi.fn()} />,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Service' }));
    expect(field('Unit').value).toBe('hr');
    cleanup();

    const broken = vi.fn(async () => Promise.reject(new Error('offline')));
    render(
      <EntityForm
        formId="f"
        surface={{ ...bare, id: 'offline', loadPresets: broken }}
        record={null}
        onSubmit={vi.fn()}
      />,
    );
    await vi.waitFor(() => expect(broken).toHaveBeenCalled());
    expect(screen.queryByRole('region', { name: 'Templates' })).toBeNull();
    type('Name', 'Still works');
    expect(field('Name').value).toBe('Still works');
  });

  it('keeps the buttons where they are when one is picked', async () => {
    const presets = ['One', 'Two', 'Three'].map((label) => ({ id: label, label, values: {} }));
    render(
      <EntityForm
        formId="f"
        surface={{ ...surface, id: 'still', entity: 'Still', presets }}
        record={null}
        onSubmit={vi.fn()}
      />,
    );
    const names = () =>
      within(screen.getByRole('region', { name: 'Templates' }))
        .getAllByRole('button')
        .map((button) => button.textContent);
    const before = names();
    fireEvent.click(await screen.findByRole('button', { name: 'Three' }));
    expect(names()).toEqual(before);
  });

  it('opens with the template a link asked for, once', async () => {
    render(
      <EntityForm
        formId="f"
        surface={surface}
        record={null}
        templateId={surface.presets![0]!.id}
        onSubmit={vi.fn()}
      />,
    );
    const chip = await screen.findByRole('button', { name: surface.presets![0]!.label });
    expect(chip.getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(chip);
    expect(chip.getAttribute('aria-pressed')).toBe('false');
  });

  it('offers no templates while editing or duplicating', () => {
    const { rerender } = render(
      <EntityForm
        formId="f"
        surface={surface}
        record={{ id: 'p', name: 'A' }}
        onSubmit={vi.fn()}
      />,
    );
    expect(screen.queryByRole('region', { name: 'Templates' })).toBeNull();
    rerender(
      <EntityForm
        key="copy"
        formId="f"
        surface={surface}
        record={null}
        seed={{ name: 'A (copy)' }}
        onSubmit={vi.fn()}
      />,
    );
    expect(screen.queryByRole('region', { name: 'Templates' })).toBeNull();
  });

  it('leaves out what a template points at in another company, and says so', async () => {
    const withCategory: ErpEntitySurface = {
      ...surface,
      fields: [
        ...surface.fields,
        { key: 'category_id', label: 'Category', type: 'ref', refEntity: 'Category' },
        { key: 'tax_id', label: 'Tax number', type: 'text' },
      ],
    };
    const show = () =>
      render(<EntityForm formId="f" surface={withCategory} record={null} onSubmit={vi.fn()} />);
    const values = () => [field('Unit').value, field('Category').value, field('Tax number').value];
    open.company = 'co-1';
    show();
    type('Unit', 'visit');
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Save as template' }));
    fireEvent.change(dialog.getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Visit' },
    });
    fireEvent.click(dialog.getByRole('button', { name: 'Save template' }));
    const saved = library().getState().items[0]!;
    library().save({
      ...saved,
      payload: { ...(saved.payload as object), category_id: 'cat-1', tax_id: '555-1' },
    });
    cleanup();

    show();
    fireEvent.click(screen.getByRole('button', { name: 'Visit' }));
    expect(values()).toEqual(['visit', 'cat-1', '']);
    expect(screen.queryByText(/another company/)).toBeNull();
    cleanup();

    open.company = 'co-2';
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Visit' }));
    expect(values()).toEqual(['visit', '', '']);
    expect(screen.getByRole('status').textContent).toBe(
      'Saved in another company, so the records picked in Category are left out.',
    );
  });

  it('keeps a save shortcut pressed in a template dialog away from the record', async () => {
    const submit = vi.fn();
    render(<EntityForm formId="f" surface={surface} record={null} onSubmit={submit} />);
    type('Name', 'Site visit');
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = await screen.findByRole('dialog', { name: 'Save as template' });
    const name = within(dialog).getByRole('textbox', { name: /^Name/ });
    fireEvent.keyDown(name, { key: 'Enter', metaKey: true });
    fireEvent.keyDown(name, { key: 's', ctrlKey: true });
    expect(submit).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));

    fireEvent.keyDown(field('Name'), { key: 's', ctrlKey: true });
    expect(submit).toHaveBeenCalledWith({ name: 'Site visit', taxable: false });
  });

  it('keeps the moving month of a template in the one saved from it', async () => {
    const rent: ErpEntitySurface = {
      ...surface,
      id: 'rents',
      entity: 'Rent',
      presets: [
        {
          id: 'rent',
          label: 'Rent',
          values: { name: 'Rent for {{@month}}', brand: 'Due by {{@monthEnd}}', unit: 'month' },
        },
      ],
    };
    render(<EntityForm formId="f" surface={rent} record={null} onSubmit={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Rent' }));
    expect(field('Name').value).toMatch(/^Rent for \p{L}+ \d{4}$/u);
    type('Brand', 'Due on Friday');
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Save as template' }));
    const name = dialog.getByRole<HTMLInputElement>('textbox', { name: /^Name/ });
    expect(name.value).toBe('');
    fireEvent.change(name, { target: { value: 'Garage' } });
    fireEvent.click(dialog.getByRole('button', { name: 'Save template' }));
    expect(templateLibrary('erp', 'entity:Rent').getState().items).toMatchObject([
      {
        title: 'Garage',
        payload: { name: 'Rent for {{@month}}', brand: 'Due on Friday', unit: 'month' },
      },
    ]);
  });
});
