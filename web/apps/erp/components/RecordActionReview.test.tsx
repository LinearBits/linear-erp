// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { RecordActionReview } from './RecordActionReview';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it('finds an action by required input, previews the selected action and copies its record context', async () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal('navigator', { clipboard: { writeText } });
  const run = vi.fn();
  const action = {
    id: 'cancel',
    label: 'Cancel order',
    confirm: 'Return the reserved stock?',
    reason: { label: 'Reason', required: true },
    run,
  };
  const preview = vi.fn();
  render(
    <RecordActionReview
      title="Order 104"
      actions={[action, { id: 'ship', label: 'Ship', run }]}
      busy={false}
      onPreview={preview}
    />,
  );
  fireEvent.click(screen.getByText(/Review available actions/));
  fireEvent.change(screen.getByLabelText('Find a record action'), {
    target: { value: 'reason reserved' },
  });
  expect(screen.queryByText('Preview Ship')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Preview Cancel order' }));
  expect(preview).toHaveBeenCalledWith(action);
  expect(run).not.toHaveBeenCalled();
  fireEvent.click(screen.getByLabelText('Copy Cancel order summary'));
  await waitFor(() =>
    expect(writeText).toHaveBeenCalledWith(
      'Order 104\nCancel order\nReturn the reserved stock?\nReason',
    ),
  );
});
