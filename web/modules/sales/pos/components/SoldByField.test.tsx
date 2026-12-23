// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { SoldByField } from './SoldByField';

const api = vi.hoisted(() => ({ call: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: api.call }));

beforeEach(() => {
  api.call.mockReset();
  resetErpResourcesForTests();
});
afterEach(cleanup);

const field = (value = '', onChange = vi.fn()) => {
  render(<SoldByField cashierId="e1" cashierName="Mona" value={value} onChange={onChange} />);
  return onChange;
};

describe('who sold the order', () => {
  it('is the cashier until somebody else is chosen', async () => {
    api.call.mockResolvedValue([
      { employee_id: 'e1', name: 'Mona' },
      { employee_id: 'e2', name: 'Karim', employee_number: '7' },
      { employee_id: 'e3', name: 'Karim', employee_number: '9' },
    ]);
    const onChange = field();
    const select = screen.getByLabelText<HTMLSelectElement>('Sold by');
    await waitFor(() => expect(select.options).toHaveLength(3));
    expect([...select.options].map((o) => o.text)).toEqual([
      'Mona (cashier)',
      'Karim (7)',
      'Karim (9)',
    ]);
    expect(select.value).toBe('');
    fireEvent.change(select, { target: { value: 'e3' } });
    expect(onChange).toHaveBeenCalledWith('e3');
  });

  it('keeps the choice of a parked order whose seller has left', async () => {
    api.call.mockResolvedValue([{ employee_id: 'e2', name: 'Karim' }]);
    field('e9');
    const select = screen.getByLabelText<HTMLSelectElement>('Sold by');
    await waitFor(() => expect(select.options).toHaveLength(3));
    expect(select.value).toBe('e9');
  });

  it('says the sale counts for the cashier when the staff cannot be read', async () => {
    api.call.mockRejectedValue(new Error('down'));
    field();
    expect(await screen.findByText(/counts for the cashier/)).toBeTruthy();
  });
});
