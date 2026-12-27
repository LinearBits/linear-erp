// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CreateCustomTableSheet } from './CreateCustomTableSheet';

const onCreate = vi.fn();
const write = () => fireEvent.click(screen.getByRole('button', { name: 'Write the table' }));
const type = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

beforeEach(() => {
  onCreate.mockClear();
  render(
    <CreateCustomTableSheet
      takenKeys={new Set(['custom.carrier'])}
      onCreate={onCreate}
      onClose={vi.fn()}
    />,
  );
});
afterEach(cleanup);

describe('a new table for workflows', () => {
  it('needs a name, and makes the key from it', () => {
    write();
    expect(screen.getByText('Give the table a name.')).toBeTruthy();
    expect(onCreate).not.toHaveBeenCalled();
    type(/What do you call it\?/, 'Carrier');
    write();
    expect(onCreate).toHaveBeenCalledWith('custom.carrier_2', { name: 'Carrier', shape: 'table' });
  });

  it('starts from a ready-made table', () => {
    type(/What do you call it\?/, 'Discounts');
    fireEvent.click(screen.getByRole('radio', { name: /discount/i }));
    write();
    expect(onCreate).toHaveBeenCalledWith('custom.discounts', {
      name: 'Discounts',
      shape: 'table',
      starter: 'volume-discount',
    });
  });

  it('says why a key of one’s own cannot be used', () => {
    type(/What do you call it\?/, 'Carrier');
    type(/^Key/, 'carrier');
    write();
    expect(
      screen.getByText(
        'The key under “For developers” cannot be used. Another table has this key.',
      ),
    ).toBeTruthy();
    type(/^Key/, 'By weight!');
    expect(
      screen.getByText(/^The key under “For developers” cannot be used\. Use small/),
    ).toBeTruthy();
    expect(onCreate).not.toHaveBeenCalled();
    type(/^Key/, 'by-weight');
    write();
    expect(onCreate).toHaveBeenCalledWith('custom.by-weight', { name: 'Carrier', shape: 'table' });
  });
});
