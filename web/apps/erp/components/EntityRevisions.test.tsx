/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mockState = vi.hoisted(() => ({
  data: undefined as unknown,
  error: null as string | null,
  loading: false,
  reload: vi.fn(),
}));

vi.mock('./useReviewResource', () => ({
  useReviewResource: () => mockState,
}));

import { EntityRevisionsPanel } from './EntityRevisions';

afterEach(() => {
  cleanup();
  mockState.data = undefined;
  mockState.error = null;
  mockState.loading = false;
  mockState.reload.mockReset();
});

describe('EntityRevisionsPanel', () => {
  it('shows AlertError with retry when revisions fail to load', () => {
    mockState.error = 'Service returned 503';
    render(<EntityRevisionsPanel entity="Invoice" recordId="inv-1" />);
    fireEvent.click(screen.getByRole('button', { name: /Revision history/i }));

    expect(screen.getByRole('alert').textContent).toContain('503 Service Temporarily Unavailable');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mockState.reload).toHaveBeenCalledOnce();
  });

  it('defaults to AuditDiffViewer field diff and toggles to raw JSON', () => {
    mockState.data = [
      {
        id: 'rev-1',
        created_at: '2026-12-18T10:00:00Z',
        changed_fields: ['status'],
        previous_data: { status: 'draft', total: 100 },
        new_data: { status: 'posted', total: 100 },
      },
    ];
    render(<EntityRevisionsPanel entity="Invoice" recordId="inv-1" />);
    fireEvent.click(screen.getByRole('button', { name: /Revision history/i }));
    fireEvent.click(screen.getByRole('button', { name: /View changes/i }));

    expect(screen.getByText('Field changes')).toBeTruthy();
    expect(screen.getByText('draft')).toBeTruthy();
    expect(screen.getByText('posted')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'JSON' }));
    expect(screen.queryByText('Field changes')).toBeNull();
    expect(screen.getByText('Before')).toBeTruthy();
    expect(screen.getByText('After')).toBeTruthy();
  });
});
