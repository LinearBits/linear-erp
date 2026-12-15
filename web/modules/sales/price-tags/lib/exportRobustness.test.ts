import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ResolvedLabel } from '../types';

/**
 * What an image export must never do: hand back a blank file, a file drawn
 * with the wrong font, or an error that does not say which design broke.
 */

function label(widthMm: number, heightMm: number): ResolvedLabel {
  return {
    widthMm,
    heightMm,
    background: { fill: '#ffffff' },
    primitives: [],
    warnings: [],
  };
}

interface FakeCanvas {
  width: number;
  height: number;
  released: boolean;
}

interface CanvasBehaviour {
  /** False for a canvas that accepts the size and draws nothing. */
  holds?: boolean | undefined;
  /** Null for a browser that refuses to encode. */
  blob?: Blob | null | undefined;
  decodes?: boolean | undefined;
}

function stubBrowser(behaviour: CanvasBehaviour = {}): {
  canvases: FakeCanvas[];
  images: number;
} {
  const canvases: FakeCanvas[] = [];
  const counts = { images: 0 };
  const holds = behaviour.holds ?? true;
  const decodes = behaviour.decodes ?? true;

  vi.stubGlobal('document', {
    createElement: () => {
      const canvas: FakeCanvas & Record<string, unknown> = {
        width: 0,
        height: 0,
        released: false,
        getContext: () => ({
          fillStyle: '',
          fillRect: () => undefined,
          clearRect: () => undefined,
          drawImage: () => undefined,
          getImageData: () => ({ data: [0, 0, 0, holds ? 255 : 0] }),
        }),
        toBlob: (done: (blob: Blob | null) => void) => {
          done(
            behaviour.blob === undefined ? new Blob(['x'], { type: 'image/png' }) : behaviour.blob,
          );
        },
        toDataURL: () => 'data:image/png;base64,AA==',
      };
      // A release shrinks the canvas to 1 × 1; record that it happened.
      Object.defineProperty(canvas, 'released', {
        get: () => canvas.width === 1 && canvas.height === 1,
      });
      canvases.push(canvas as unknown as FakeCanvas);
      return canvas;
    },
  });

  class FakeImage {
    src = '';
    constructor() {
      counts.images += 1;
    }
    decode(): Promise<void> {
      return decodes ? Promise.resolve() : Promise.reject(new Error('decode failed'));
    }
  }
  vi.stubGlobal('Image', FakeImage);

  return {
    canvases,
    get images() {
      return counts.images;
    },
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

describe('image export size guard', () => {
  it('refuses a poster no browser can draw before it renders anything', async () => {
    const browser = stubBrowser();
    const { exportLabelImage } = await import('./pngExport');

    await expect(
      exportLabelImage(label(297, 420), 600, { dpiOptions: [150, 300, 600] }),
    ).rejects.toThrow(/megapixels/);
    // Nothing was drawn and no canvas was allocated: the check came first.
    expect(browser.images).toBe(0);
    expect(browser.canvases).toHaveLength(0);
  });

  it('names the resolution that would work', async () => {
    stubBrowser();
    const { exportLabelImage } = await import('./pngExport');

    await expect(
      exportLabelImage(label(297, 420), 600, { dpiOptions: [150, 300, 600] }),
    ).rejects.toThrow(/Export at 300 dpi instead/);
  });

  it('catches a canvas that accepted the size and kept nothing', async () => {
    stubBrowser({ holds: false });
    const { exportLabelImage } = await import('./pngExport');

    await expect(exportLabelImage(label(60, 40), 300, { designName: 'Shelf tag' })).rejects.toThrow(
      /“Shelf tag”: this browser ran out of room for a 709 × 472/,
    );
  });

  it('lets ordinary print sizes through', async () => {
    stubBrowser();
    const { exportLabelImage } = await import('./pngExport');

    await expect(exportLabelImage(label(297, 420), 300)).resolves.toBeInstanceOf(Blob);
  });
});

describe('image export failures', () => {
  it('names the design whose artwork could not be decoded', async () => {
    stubBrowser({ decodes: false });
    const { exportLabelImage } = await import('./pngExport');

    await expect(
      exportLabelImage(label(60, 40), 300, { designName: 'Ramadan offer' }),
    ).rejects.toThrow(/“Ramadan offer”: the design could not be drawn/);
  });

  it('still explains itself when the caller has no name to give', async () => {
    stubBrowser({ decodes: false });
    const { exportLabelImage } = await import('./pngExport');

    await expect(exportLabelImage(label(60, 40), 300)).rejects.toThrow(
      /^the design could not be drawn as an image/,
    );
  });

  it('reports an encoder that hands back nothing', async () => {
    stubBrowser({ blob: null });
    const { exportLabelImage } = await import('./pngExport');

    await expect(exportLabelImage(label(60, 40), 300)).rejects.toThrow(/PNG encoding failed/);
  });
});

describe('canvas release', () => {
  it('frees the canvas after a successful export', async () => {
    const browser = stubBrowser();
    const { exportLabelImage } = await import('./pngExport');

    await exportLabelImage(label(60, 40), 300);

    expect(browser.canvases).toHaveLength(1);
    expect(browser.canvases[0]!.released).toBe(true);
  });

  it('frees the canvas even when the encoder fails', async () => {
    const browser = stubBrowser({ blob: null });
    const { exportLabelImage } = await import('./pngExport');

    await expect(exportLabelImage(label(60, 40), 300)).rejects.toThrow();

    expect(browser.canvases[0]!.released).toBe(true);
  });

  it('frees a canvas the browser could not really give', async () => {
    const browser = stubBrowser({ holds: false });
    const { exportLabelImage } = await import('./pngExport');

    await expect(exportLabelImage(label(60, 40), 300)).rejects.toThrow();

    expect(browser.canvases[0]!.released).toBe(true);
  });
});

describe('font fetch failures', () => {
  it('says what could not be loaded and that trying again is worth it', async () => {
    const { fontFetchMessage } = await import('./fontLoader');

    expect(
      fontFetchMessage(
        '/erp-apps/price-tags/fonts/Cairo-Regular.ttf',
        new Response('', {
          status: 404,
        }),
      ),
    ).toBe(
      'Couldn’t load the font Cairo-Regular.ttf (HTTP 404). Check your connection and try the export again; exporting without it would change how the text looks.',
    );
  });

  it('says so plainly when the tab is offline', async () => {
    const { fontFetchMessage } = await import('./fontLoader');

    expect(
      fontFetchMessage(
        '/erp-apps/price-tags/fonts/Inter-Bold.ttf',
        new TypeError('Failed to fetch'),
      ),
    ).toContain('you may be offline');
  });

  it('throws rather than letting a PDF fall back to another face', async () => {
    const realFetch = globalThis.fetch;
    globalThis.fetch = (async () => {
      throw new TypeError('Failed to fetch');
    }) as typeof fetch;
    try {
      const { loadFontBase64 } = await import('./fontLoader');
      await expect(
        loadFontBase64('/erp-apps/price-tags/fonts/Missing-Regular.ttf'),
      ).rejects.toThrow(/Couldn’t load the font Missing-Regular\.ttf/);
      // The failure is not cached, so pressing Export again really retries.
      await expect(
        loadFontBase64('/erp-apps/price-tags/fonts/Missing-Regular.ttf'),
      ).rejects.toThrow(/Couldn’t load the font/);
    } finally {
      globalThis.fetch = realFetch;
    }
  });
});
