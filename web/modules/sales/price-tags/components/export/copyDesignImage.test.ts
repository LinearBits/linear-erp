import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ShareEnvironment } from '../../lib/shareExport';
import { emptyDoc, withSampleProducts } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import { MemoryStorage } from '../../test/memoryStorage';
import {
  copiedMessage,
  copyDesignImage,
  copyImageMenuItems,
  copyTargetNodeId,
  designImageSource,
  type CopyDesignDeps,
} from './copyDesignImage';
import { EXPORT_PREFS_KEY } from './exportPrefs';

const memory = new MemoryStorage();

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  };
});

const store = () => useProjectStore.getState();

function addDesign(name = 'Olive oil tag'): string {
  return store().addLabel({
    name,
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
}

class FakeClipboardItem {
  constructor(readonly items: Record<string, Blob | Promise<Blob>>) {}
}

function env(
  write: (items: FakeClipboardItem[]) => Promise<void> = async (items) => {
    await items[0]!.items['image/png'];
  },
): ShareEnvironment {
  return {
    navigator: { clipboard: { write } },
    ClipboardItem: FakeClipboardItem,
    isSecureContext: true,
  };
}

const png = () => new Blob(['png'], { type: 'image/png' });

function deps(overrides: Partial<CopyDesignDeps> = {}) {
  const notify = vi.fn();
  const render = vi.fn(async () => png());
  return {
    notify,
    render,
    value: { env: env(), notify, render, ...overrides } as CopyDesignDeps,
  };
}

beforeEach(() => {
  memory.clear();
  store().loadDoc(withSampleProducts(emptyDoc('Copy test')));
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('copyTargetNodeId', () => {
  const nodes = [
    { id: 'a', selected: false },
    { id: 'b', selected: true },
    { id: 'c', selected: true },
  ];

  it('prefers the design being edited, then the selection, then the first', () => {
    expect(copyTargetNodeId(nodes, 'c')).toBe('c');
    expect(copyTargetNodeId(nodes, null)).toBe('b');
    expect(copyTargetNodeId(nodes, 'gone')).toBe('b');
    expect(
      copyTargetNodeId(
        nodes.map((node) => ({ ...node, selected: false })),
        null,
      ),
    ).toBe('a');
    expect(copyTargetNodeId([], null)).toBeNull();
  });
});

describe('designImageSource', () => {
  it('snapshots the design, its product and the saved image settings', () => {
    const nodeId = addDesign();
    const productId = store().productOrder[0];
    store().bindProduct(nodeId, productId!);
    memory.setItem(
      EXPORT_PREFS_KEY,
      JSON.stringify({ dpi: 600, transparent: true, raster: 'webp' }),
    );

    const source = designImageSource(nodeId);
    expect(source).toMatchObject({
      name: 'Olive oil tag',
      dpi: 600,
      transparent: true,
    });
    expect(source?.product?.id).toBe(productId);
    expect(source?.settings).toBe(store().settings);
  });

  it('never copies a transparent PNG when the saved choice is JPEG', () => {
    const nodeId = addDesign();
    memory.setItem(EXPORT_PREFS_KEY, JSON.stringify({ transparent: true, raster: 'jpeg' }));
    expect(designImageSource(nodeId)).toMatchObject({
      dpi: 300,
      transparent: false,
      product: null,
    });
  });

  it('returns null for a design that no longer exists', () => {
    expect(designImageSource('missing')).toBeNull();
  });
});

describe('copyDesignImage', () => {
  it('renders the design, copies it and confirms with the resolution', async () => {
    const nodeId = addDesign();
    const { notify, render, value } = deps();

    const outcome = await copyDesignImage(nodeId, value);

    expect(outcome).toEqual({ status: 'copied' });
    expect(render).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Olive oil tag', dpi: 300 }),
    );
    expect(notify.mock.calls).toEqual([
      ['working', 'Copying image…'],
      ['success', 'Copied “Olive oil tag” as a 300 dpi PNG. Paste it anywhere.'],
    ]);
  });

  it('writes to the clipboard in the same tick as the click', () => {
    const nodeId = addDesign();
    const write = vi.fn(async () => undefined);
    const { value } = deps({ env: env(write) });
    void copyDesignImage(nodeId, value);
    expect(write).toHaveBeenCalledTimes(1);
  });

  it('shows the reason when the clipboard refuses', async () => {
    const nodeId = addDesign();
    const blocked = new Error('Document is not focused.');
    blocked.name = 'NotAllowedError';
    const { notify, value } = deps({
      env: env(async () => {
        throw blocked;
      }),
    });

    const outcome = await copyDesignImage(nodeId, value);

    expect(outcome.status).toBe('failed');
    expect(notify).toHaveBeenLastCalledWith(
      'error',
      expect.stringContaining('didn’t allow copying'),
    );
  });

  it("shows the render error when the design can't be drawn", async () => {
    const nodeId = addDesign();
    const { notify, value } = deps({
      render: async () => {
        throw new Error('The label could not be rendered as an image');
      },
    });
    await copyDesignImage(nodeId, value);
    expect(notify).toHaveBeenLastCalledWith('error', 'The label could not be rendered as an image');
  });

  it('explains a missing design without rendering', async () => {
    const { notify, render, value } = deps();
    const outcome = await copyDesignImage('missing', value);
    expect(outcome.status).toBe('failed');
    expect(render).not.toHaveBeenCalled();
    expect(notify).toHaveBeenCalledWith('error', 'That design no longer exists.');
  });

  it('names an unnamed design generically', () => {
    expect(copiedMessage({ name: '  ', dpi: 150 })).toBe(
      'Copied the design as a 150 dpi PNG. Paste it anywhere.',
    );
  });
});

describe('copyImageMenuItems', () => {
  it('adds a Copy as image entry that copies the clicked design', () => {
    const copy = vi.fn();
    const items = copyImageMenuItems('node-7', env(), copy);
    expect(items).toHaveLength(1);
    expect(items[0]).toMatchObject({
      id: 'copy-image',
      label: 'Copy as image',
    });
    expect(items[0]!.title).toContain('PNG');
    items[0]!.onSelect();
    expect(copy).toHaveBeenCalledWith('node-7');
  });

  it("leaves the menu alone where images can't be copied", () => {
    expect(copyImageMenuItems('node-7', { ...env(), ClipboardItem: undefined })).toEqual([]);
    expect(copyImageMenuItems('node-7', {})).toEqual([]);
  });
});
