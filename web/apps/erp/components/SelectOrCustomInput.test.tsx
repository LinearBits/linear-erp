// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SelectOrCustomInput } from './SelectOrCustomInput';

afterEach(cleanup);

describe('SelectOrCustomInput', () => {
  it('takes focus along when it changes between the list and free text', () => {
    render(
      <SelectOrCustomInput
        name="currency"
        value="USD"
        suggestions={[{ value: 'USD', label: 'US dollar' }]}
        onChange={vi.fn()}
      />,
    );
    expect(document.activeElement).toBe(document.body);
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '__erp_custom__' } });
    expect(document.activeElement).toBe(screen.getByRole('textbox'));
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(document.activeElement).toBe(screen.getByRole('combobox'));
  });
});
