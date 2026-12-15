/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ReviewSubmitDialog } from './ReviewSubmitDialog';

afterEach(cleanup);

describe('ReviewSubmitDialog', () => {
  it('displays before/after diff rows and invokes onConfirm', () => {
    const onConfirm = vi.fn();
    render(
      <ReviewSubmitDialog
        open
        onClose={() => undefined}
        rows={[
          { id: 'role', type: 'update', label: 'Role', before: 'Cashier', after: 'Manager' },
          { id: 'exp', type: 'add', label: 'Ends on', before: 'No expiry', after: '2027-01-31' },
        ]}
        onConfirm={onConfirm}
      />,
    );

    expect(screen.getByText('Cashier')).toBeTruthy();
    expect(screen.getByText('Manager')).toBeTruthy();
    expect(screen.getByText('2027-01-31')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Apply changes' }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});
