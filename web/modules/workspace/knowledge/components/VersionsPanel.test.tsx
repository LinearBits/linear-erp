// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { VersionsPanel } from './VersionsPanel';

const listEntities = vi.fn();

vi.mock('@erp-platform/api/client', () => ({
  listEntities: (...args: unknown[]) => listEntities(...args) as Promise<unknown>,
}));

const version = {
  id: 'v1',
  version_number: 1,
  title: 'Closing the till',
  content: 'Count the cash.',
  change_summary: 'First draft',
  created_by_name: 'Ana',
  created_at: '2026-11-18T10:00:00Z',
};

function renderPanel() {
  return render(
    <VersionsPanel
      documentId="doc-1"
      current="Count the cash."
      unsaved={false}
      onRestore={vi.fn()}
    />,
  );
}

beforeEach(() => {
  resetErpResourcesForTests();
  listEntities.mockReset();
});
afterEach(cleanup);

describe('VersionsPanel', () => {
  it('searches revisions, reverses their order and offers the selected version text for copying', async () => {
    listEntities.mockResolvedValueOnce({
      items: [{ ...version, id: 'v2', version_number: 2, change_summary: 'Second draft' }, version],
      total: 2,
    });
    renderPanel();
    await screen.findByText('Second draft');
    fireEvent.click(screen.getByRole('button', { name: 'Oldest first' }));
    expect(
      within(screen.getByRole('list', { name: 'Versions' })).getAllByRole('button')[0]?.textContent,
    ).toContain('v1');
    fireEvent.change(screen.getByLabelText('Search loaded versions'), {
      target: { value: 'ana second' },
    });
    expect(screen.queryByText('First draft')).toBeNull();
    fireEvent.click(screen.getByText('Second draft'));
    expect(screen.getByLabelText('Copy version text')).toBeTruthy();
  });
  it('shows the failure card in place of the list when the versions never loaded', async () => {
    listEntities.mockRejectedValueOnce(new Error('The server is down.'));
    renderPanel();

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Could not load the versions.')).toBeTruthy();
    expect(within(alert).getByText('The server is down.')).toBeTruthy();

    listEntities.mockResolvedValueOnce({ items: [version], total: 1 });
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('1 earlier version')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
