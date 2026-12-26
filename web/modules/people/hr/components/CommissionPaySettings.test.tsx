// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CommissionPaySettings } from './CommissionPaySettings';

afterEach(cleanup);

describe('CommissionPaySettings', () => {
  it('asks how the payslip shows commission only once payroll pays it', () => {
    const onChange = vi.fn();
    const { rerender } = render(
      <CommissionPaySettings value={{}} disabled={false} onChange={onChange} />,
    );
    expect(screen.queryByLabelText(/^Name on the payslip/)).toBeNull();
    fireEvent.click(screen.getByLabelText('Pay commission with payroll'));
    expect(onChange).toHaveBeenLastCalledWith('commission_with_payroll', true);

    rerender(
      <CommissionPaySettings
        value={{ commission_with_payroll: true, commission_pay_name: 'Shop commission' }}
        disabled={false}
        onChange={onChange}
      />,
    );
    const name = screen.getByLabelText<HTMLInputElement>(/^Name on the payslip/);
    expect(name.value).toBe('Shop commission');
    fireEvent.change(name, { target: { value: 'Commission' } });
    expect(onChange).toHaveBeenLastCalledWith('commission_pay_name', 'Commission');
    fireEvent.click(screen.getByLabelText('Commission counts for income tax'));
    expect(onChange).toHaveBeenLastCalledWith('commission_taxable', false);
  });
});
