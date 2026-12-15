/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { ArchivedRibbon, getRecordInactiveState } from './ArchivedRibbon';

afterEach(cleanup);

describe('ArchivedRibbon', () => {
  it('returns null for active records', () => {
    expect(getRecordInactiveState({ id: '1', status: 'open', is_active: true })).toBeNull();
    const { container } = render(<ArchivedRibbon record={{ id: '1', status: 'open' }} />);
    expect(container.firstChild).toBeNull();
  });

  it('renders an Archived ribbon with reason for archived records', () => {
    render(
      <ArchivedRibbon
        record={{ id: '1', archived: true, archive_reason: 'Replaced by SKU-200' }}
      />,
    );
    expect(screen.getByRole('status').textContent).toContain('Archived');
    expect(screen.getByRole('status').textContent).toContain('Replaced by SKU-200');
  });

  it('renders a Voided ribbon for voided status records', () => {
    render(<ArchivedRibbon record={{ id: '2', status: 'voided', void_reason: 'Duplicate' }} />);
    expect(screen.getByRole('status').getAttribute('data-record-state')).toBe('voided');
    expect(screen.getByRole('status').textContent).toContain('Voided');
  });
});
