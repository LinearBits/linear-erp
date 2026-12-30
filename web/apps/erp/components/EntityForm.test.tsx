// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import { EntityForm } from './EntityForm';

afterEach(cleanup);

const surface: ErpEntitySurface = {
  id: 'contacts',
  title: 'Contacts',
  noun: 'Contact',
  entity: 'Contact',
  resource: 'contacts',
  fields: [
    { key: 'name', label: 'Name', type: 'text', required: true },
    { key: 'office', label: 'Office', type: 'text', editableIn: ['draft'] },
    { key: 'city', label: 'City', type: 'text', required: true },
    { key: 'notes', label: 'Notes', type: 'longtext' },
    { key: 'config', label: 'Settings', type: 'json' },
    { key: 'owner', label: 'Owner', type: 'text', readOnly: true },
  ],
};

describe('EntityForm', () => {
  it('shows locked references as disabled values and keeps only editable changes', () => {
    const request: ErpEntitySurface = {
      ...surface,
      fields: [
        {
          key: 'warehouse_id',
          label: 'For warehouse',
          type: 'ref',
          refEntity: 'Warehouse',
          editableIn: ['submitted'],
        },
        { key: 'notes', label: 'Notes', type: 'text' },
      ],
    };
    const save = vi.fn();
    const { container } = render(
      <EntityForm
        formId="request"
        surface={request}
        record={{ status: 'ordered', warehouse_id: 'w1' }}
        onSubmit={save}
      />,
    );
    expect(screen.getByRole('textbox', { name: 'For warehouse' })).toHaveProperty('disabled', true);
    expect(screen.queryByRole('combobox', { name: 'For warehouse' })).toBeNull();
    fireEvent.change(screen.getByRole('textbox', { name: 'Notes' }), {
      target: { value: 'Check' },
    });
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenCalledWith({ notes: 'Check' });
  });

  it('jumps to the next empty field and restores a reset draft until another edit', () => {
    render(<EntityForm formId="contact" surface={surface} record={null} onSubmit={vi.fn()} />);
    const name = screen.getByRole<HTMLInputElement>('textbox', { name: 'Name' });
    const city = screen.getByRole<HTMLInputElement>('textbox', { name: 'City' });
    fireEvent.click(screen.getByRole('button', { name: '2 required · Name' }));
    expect(document.activeElement).toBe(name);
    fireEvent.change(name, { target: { value: 'Lee' } });
    fireEvent.click(screen.getByRole('button', { name: '1 required · City' }));
    expect(document.activeElement).toBe(city);
    fireEvent.change(city, { target: { value: 'Seoul' } });
    fireEvent.click(screen.getByRole('button', { name: 'Review changes (2)' }));
    fireEvent.click(screen.getByRole('button', { name: 'Go to Name' }));
    expect(document.activeElement).toBe(name);
    const reset = () => fireEvent.click(screen.getByRole('button', { name: 'Reset all changes' }));
    reset();
    expect([name.value, city.value]).toEqual(['', '']);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Undo reset' }));
    fireEvent.click(screen.getByRole('button', { name: 'Undo reset' }));
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Review changes (2)' }));
    expect([name.value, city.value]).toEqual(['Lee', 'Seoul']);
    reset();
    fireEvent.change(city, { target: { value: 'Lima' } });
    expect(screen.queryByRole('button', { name: 'Undo reset' })).toBeNull();
  });

  it('names the company’s own fields on a new record even when all are left empty', () => {
    const own: ErpEntitySurface = {
      ...surface,
      fields: [
        { key: 'name', label: 'Name', type: 'text' },
        { key: 'custom_fields.area', label: 'Delivery area', type: 'text' },
      ],
    };
    const save = vi.fn();
    const { container, rerender } = render(
      <EntityForm key="new" formId="contact" surface={own} record={null} onSubmit={save} />,
    );
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenLastCalledWith({ custom_fields: {} });
    fireEvent.change(screen.getByRole('textbox', { name: 'Delivery area' }), {
      target: { value: 'North' },
    });
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenLastCalledWith({ custom_fields: {}, 'custom_fields.area': 'North' });

    rerender(
      <EntityForm
        key="edit"
        formId="contact"
        surface={own}
        record={{ id: 'c1', name: 'Ana', 'custom_fields.area': 'North' }}
        onSubmit={save}
      />,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'Bo' } });
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenLastCalledWith({ name: 'Bo' });
  });

  describe('advanced options', () => {
    const people: ErpEntitySurface = {
      ...surface,
      entity: 'Employee',
      fields: [
        { key: 'full_name', label: 'Full name', type: 'text', required: true },
        { key: 'tax_id', label: 'Tax number', type: 'text' },
        { key: 'nationality', label: 'Nationality', type: 'text', required: true },
        { key: 'overtime_pay', label: 'Overtime pay', type: 'json' },
        { key: 'address', label: 'Address', type: 'text' },
      ],
    };
    const row = () => screen.getByText('Advanced options').closest('details')!;
    const form = (record: ErpRecord | null, save = vi.fn()) => (
      <EntityForm formId="person" surface={people} record={record} onSubmit={save} />
    );

    it('folds only the rare optional fields of a long form', () => {
      render(form(null));
      expect(row().open).toBe(false);
      const folded = within(row());
      expect(folded.getByLabelText('Tax number')).toBeTruthy();
      expect(folded.getByLabelText('Address')).toBeTruthy();
      expect(folded.queryByLabelText(/Full name/)).toBeNull();
      expect(folded.queryByLabelText(/Nationality/)).toBeNull();
    });

    it('opens by itself for a record that uses one of them', () => {
      render(form({ id: 'e1', full_name: 'Mona', tax_id: 'EG-1' }));
      expect(row().open).toBe(true);
    });

    it('opens again and focuses the folded field that cannot be saved', () => {
      const save = vi.fn();
      const { container } = render(form(null, save));
      fireEvent.change(screen.getByLabelText(/Full name/), { target: { value: 'Mona' } });
      fireEvent.change(screen.getByLabelText('Overtime pay'), { target: { value: '{' } });
      expect(row().open).toBe(true);
      row().open = false;
      fireEvent.submit(container.querySelector('form')!);
      expect(save).not.toHaveBeenCalled();
      expect(row().open).toBe(true);
      expect(document.activeElement).toBe(screen.getByLabelText('Overtime pay'));
    });

    it('opens when the browser refuses a folded field', () => {
      render(form(null));
      fireEvent.invalid(screen.getByLabelText('Address'));
      expect(row().open).toBe(true);
    });

    it('reopens a folded section when reviewing an edit', () => {
      render(form({ id: 'e1', full_name: 'Mona', tax_id: 'EG-1' }));
      const input = screen.getByLabelText('Tax number');
      fireEvent.change(input, { target: { value: 'EG-2' } });
      row().open = false;
      fireEvent.click(screen.getByRole('button', { name: 'Review changes (1)' }));
      fireEvent.click(screen.getByRole('button', { name: 'Go to Tax number' }));
      expect(row().open).toBe(true);
      expect(document.activeElement).toBe(input);
    });
  });

  it('preserves field order and locks while allowing a single edit to be undone', () => {
    const save = vi.fn();
    const changed = vi.fn();
    const record = { name: 'Ana', city: 'Lima', status: 'active', office: 'HQ' };
    const { container } = render(
      <EntityForm
        formId="contact"
        surface={surface}
        record={record}
        onSubmit={save}
        onChangedCountChange={changed}
      />,
    );
    expect(screen.getAllByRole('textbox').map((field) => field.getAttribute('name'))).toEqual([
      'name',
      'office',
      'city',
      'notes',
      'config',
    ]);
    expect(screen.getByRole<HTMLInputElement>('textbox', { name: 'Office' }).disabled).toBe(true);
    const group = screen.getByRole('group', { name: 'Optional fields' });
    const notes = within(group).getByRole('textbox', { name: 'Notes' });
    const name = screen.getByRole<HTMLInputElement>('textbox', { name: 'Name' });
    fireEvent.change(notes, { target: { value: 'Priority' } });
    fireEvent.change(name, { target: { value: 'Maria' } });
    expect(changed).toHaveBeenLastCalledWith(2);
    fireEvent.click(screen.getByRole('button', { name: 'Reset Name' }));
    expect(name.value).toBe('Ana');
    expect(document.activeElement).toBe(name);
    expect(changed).toHaveBeenLastCalledWith(1);
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenCalledWith({ notes: 'Priority' });
  });

  it('restores seeded values and clears a validation error without submitting the form', () => {
    const save = vi.fn();
    const seed = { name: 'Lee', city: 'Seoul', config: { active: true } };
    const { container } = render(
      <EntityForm formId="contact" surface={surface} record={null} seed={seed} onSubmit={save} />,
    );
    const input = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Settings' });
    fireEvent.change(input, { target: { value: '{' } });
    fireEvent.submit(container.querySelector('form')!);
    expect(screen.getByText(/not valid JSON/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset Settings' }));
    expect(screen.queryByText(/not valid JSON/)).toBeNull();
    expect(JSON.parse(input.value)).toEqual(seed.config);
    expect(save).not.toHaveBeenCalled();
  });

  it('applies form presets, dynamic defaults, integer option dropdowns, and unit pickers on create', () => {
    const save = vi.fn();
    const productSurface: ErpEntitySurface = {
      id: 'products',
      title: 'Products',
      noun: 'Product',
      entity: 'Product',
      resource: 'product',
      presets: [
        {
          id: 'service',
          label: 'Billable service',
          description: 'Hourly service without stock tracking.',
          values: { unit_of_measure: 'hr', fiscal_month: 7 },
        },
      ],
      fields: [
        { key: 'name', label: 'Name', type: 'text', required: true },
        {
          key: 'unit_of_measure',
          label: 'Unit',
          type: 'text',
          refEntity: 'UnitOfMeasure',
          refValueField: 'abbreviation',
          defaultValue: 'unit',
        },
        {
          key: 'currency',
          label: 'Currency',
          type: 'text',
          defaultFrom: 'companyCurrency',
          suggestions: [
            { value: 'USD', label: 'USD — US Dollar ($)' },
            { value: 'EUR', label: 'EUR — Euro (€)' },
          ],
        },
        {
          key: 'fiscal_month',
          label: 'Fiscal month',
          type: 'integer',
          defaultValue: 1,
          options: [
            { value: '1', label: 'January' },
            { value: '7', label: 'July' },
          ],
        },
      ],
    };
    const { container } = render(
      <EntityForm formId="prod" surface={productSurface} record={null} onSubmit={save} />,
    );
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Unit' }).value).toBe('unit');
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Currency' }).value).toBe('USD');
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Fiscal month' }).value).toBe(
      '1',
    );

    fireEvent.click(screen.getByRole('button', { name: 'Billable service' }));
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Unit' }).value).toBe('hr');
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Fiscal month' }).value).toBe(
      '7',
    );

    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Consulting' },
    });
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenCalledWith({
      name: 'Consulting',
      unit_of_measure: 'hr',
      currency: 'USD',
      fiscal_month: 7,
    });
  });

  it('omits blank optional fields on create so database defaults apply', () => {
    const save = vi.fn();
    const projectSurface: ErpEntitySurface = {
      id: 'projects',
      title: 'Projects',
      noun: 'Project',
      entity: 'Project',
      resource: 'projects',
      fields: [
        { key: 'name', label: 'Project', type: 'text', required: true },
        { key: 'budget', label: 'Budget', type: 'money' },
        { key: 'description', label: 'Description', type: 'longtext' },
      ],
    };
    const { container } = render(
      <EntityForm formId="proj" surface={projectSurface} record={null} onSubmit={save} />,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Project' }), {
      target: { value: 'Q1 Launch' },
    });
    fireEvent.submit(container.querySelector('form')!);
    expect(save).toHaveBeenCalledWith({ name: 'Q1 Launch' });
  });
});
