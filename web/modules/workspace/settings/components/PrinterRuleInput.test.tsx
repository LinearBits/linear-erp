// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { StoreRule } from '../lib/storeRuleTypes';
import { PrinterRuleInput } from './PrinterRuleInput';

const rule: StoreRule = {
  key: 'kitchen_printer_grill',
  label: 'Grill tickets print on',
  type: 'printer',
  defaultValue: '',
};

afterEach(cleanup);

describe('PrinterRuleInput', () => {
  it('asks for an address only for a network printer', () => {
    const onChange = vi.fn();
    const input = (value: string, error?: string) => (
      <PrinterRuleInput
        rule={rule}
        value={value}
        error={error}
        disabled={false}
        onChange={onChange}
      />
    );
    const { rerender } = render(input(''));
    const place = screen.getByRole<HTMLSelectElement>('combobox', { name: rule.label });
    expect(place.value).toBe('none');
    expect(screen.queryByRole('textbox')).toBeNull();
    fireEvent.change(place, { target: { value: 'till' } });
    expect(onChange).toHaveBeenLastCalledWith('till');
    fireEvent.change(place, { target: { value: 'network' } });
    expect(onChange).toHaveBeenLastCalledWith('network:');

    rerender(input('network:', 'Enter the printer’s address.'));
    const address = screen.getByRole('textbox', { name: `${rule.label}: address` });
    expect(screen.getByText('Enter the printer’s address.')).toBeTruthy();
    fireEvent.change(address, { target: { value: '192.168.1.60' } });
    expect(onChange).toHaveBeenLastCalledWith('network:192.168.1.60');
  });
});
