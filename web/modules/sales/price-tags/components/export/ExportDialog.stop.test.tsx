// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';

const renders = vi.hoisted(() => ({
  pending: [] as Array<{ resolve(blob: Blob): void; reject(cause: Error): void }>,
}));

vi.mock('../../lib/pngExport', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../lib/pngExport')>()),
  exportLabelImage: () =>
    new Promise<Blob>((resolve, reject) => {
      renders.pending.push({ resolve, reject });
    }),
}));

vi.mock('../../lib/pdfExport', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../lib/pdfExport')>()),
  resolveLabelsForExport: async (items: readonly unknown[]) => items.map(() => ({})),
}));

vi.mock('../../lib/download', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../lib/download')>()),
  downloadBlob: vi.fn(),
}));

const { ExportDialog } = await import('./ExportDialog');

const store = () => useProjectStore.getState();

function addDesign(name: string) {
  store().addLabel({
    name,
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
}

/** Lets the awaits between two renders of a batch settle. */
async function settle() {
  await act(async () => {
    await new Promise((resolve) => window.setTimeout(resolve, 5));
  });
}

async function startZip() {
  render(<ExportDialog open onClose={() => undefined} />);
  fireEvent.click(screen.getByRole('radio', { name: /File per product/ }));
  fireEvent.click(screen.getByRole('button', { name: /^Download/ }));
  await settle();
}

beforeEach(() => {
  window.localStorage.clear();
  renders.pending.length = 0;
  store().loadDoc(emptyDoc('Export stop test'));
  addDesign('Fresh Milk');
  addDesign('Orange Juice');
});

afterEach(cleanup);

describe('stopping a file-per-product export', () => {
  it('stays stopped when the file it was rendering finishes afterwards', async () => {
    await startZip();
    expect(renders.pending).toHaveLength(1);
    fireEvent.click(screen.getByRole('button', { name: 'Stop' }));
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeTruthy();

    renders.pending[0]!.resolve(new Blob(['one']));
    await settle();

    expect(screen.queryByRole('button', { name: 'Stop' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeTruthy();
    expect(renders.pending).toHaveLength(1);
  });

  it('offers the files of a failed batch only until another export starts', async () => {
    await startZip();
    renders.pending[0]!.resolve(new Blob(['one']));
    await settle();
    renders.pending[1]!.reject(new Error('Out of memory.'));
    await settle();
    expect(screen.getByRole('button', { name: /Keep the 1 that worked/ })).toBeTruthy();

    fireEvent.click(screen.getByRole('radio', { name: /^Image/ }));
    fireEvent.click(screen.getByRole('button', { name: /^Download/ }));
    await settle();
    renders.pending[2]!.reject(new Error('Out of memory.'));
    await settle();

    expect(screen.getByRole('alert')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /that worked/ })).toBeNull();
  });
});
