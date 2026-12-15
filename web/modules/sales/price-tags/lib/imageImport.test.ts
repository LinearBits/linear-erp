import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  estimateDataUrlBytes,
  importImageFile,
  MAX_IMAGE_BYTES,
  MAX_IMAGE_EDGE,
  nextImageSize,
} from './imageImport';

function fakeCanvas(calls: string[] = [], sizes: number[] = []) {
  return {
    width: 0,
    height: 0,
    getContext() {
      return {
        fillStyle: '#ffffff',
        fillRect() {
          calls.push('fillRect');
        },
        drawImage() {
          calls.push('drawImage');
        },
      };
    },
    toDataURL(type: string, quality = 1) {
      calls.push(`encode:${type}:${quality}`);
      sizes.push(Math.max(this.width, this.height));
      const factor = type === 'image/png' ? 1 : quality * 0.4;
      const bytes = Math.max(40, Math.ceil(this.width * this.height * factor));
      return `data:${type};base64,${'A'.repeat(Math.ceil((bytes * 4) / 3))}`;
    },
  };
}

function installImageMocks(
  options: {
    width?: number | undefined;
    height?: number | undefined;
    calls?: string[] | undefined;
    sizes?: number[] | undefined;
  } = {},
) {
  const close = vi.fn();
  vi.stubGlobal('createImageBitmap', async () => ({
    width: options.width ?? 600,
    height: options.height ?? 400,
    close,
  }));
  vi.stubGlobal('document', {
    createElement: () => fakeCanvas(options.calls, options.sizes),
  });
  return { close };
}

afterEach(() => vi.unstubAllGlobals());

describe('image import budgets', () => {
  it('calculates a smaller aspect-preserving size', () => {
    expect(nextImageSize(1200, 800, 1_200_000, 300_000)).toEqual({
      width: 552,
      height: 368,
    });
  });

  it('keeps transparent uploads as PNG and enforces the byte cap', async () => {
    installImageMocks();
    const result = await importImageFile({ type: 'image/png' } as File, {
      maxEdge: 600,
      maxBytes: 30_000,
    });

    expect(result.src.startsWith('data:image/png')).toBe(true);
    expect(result.bytes).toBeLessThanOrEqual(30_000);
    expect(result.widthPx).toBeLessThan(600);
    expect(result.downscaled).toBe(true);
    expect(estimateDataUrlBytes(result.src)).toBe(result.bytes);
  });

  it('flattens JPEG uploads, lowers quality to budget, and closes the decoder', async () => {
    const calls: string[] = [];
    const { close } = installImageMocks({ calls });
    const result = await importImageFile({ type: 'image/jpeg' } as File, {
      maxEdge: 600,
      maxBytes: 50_000,
    });

    expect(result.src.startsWith('data:image/jpeg')).toBe(true);
    expect(result.bytes).toBeLessThanOrEqual(50_000);
    expect(calls.indexOf('fillRect')).toBeLessThan(calls.indexOf('drawImage'));
    expect(calls.filter((call) => call.startsWith('encode:'))).toEqual([
      'encode:image/jpeg:0.9',
      'encode:image/jpeg:0.8',
      'encode:image/jpeg:0.68',
      'encode:image/jpeg:0.55',
      'encode:image/jpeg:0.42',
    ]);
    expect(close).toHaveBeenCalledOnce();
  });

  it('applies the default edge and encoded-byte budgets', async () => {
    const { close } = installImageMocks({ width: 4_000, height: 3_000 });
    const result = await importImageFile({ type: 'image/jpeg' } as File);

    expect(result.widthPx).toBe(MAX_IMAGE_EDGE);
    expect(result.heightPx).toBe(1_350);
    expect(result.bytes).toBeLessThanOrEqual(MAX_IMAGE_BYTES);
    expect(result.downscaled).toBe(true);
    expect(close).toHaveBeenCalledOnce();
  });

  it('rejects an image when even the smallest encoding exceeds the cap', async () => {
    const { close } = installImageMocks();
    await expect(
      importImageFile({ type: 'image/png' } as File, {
        maxEdge: 600,
        maxBytes: 10,
      }),
    ).rejects.toThrow('could not be optimised');
    expect(close).toHaveBeenCalledOnce();
  });

  it('never shrinks past the smallest edge it is given', () => {
    expect(nextImageSize(1000, 500, 10_000_000, 100_000, 400)).toEqual({
      width: 400,
      height: 200,
    });
    expect(nextImageSize(400, 200, 10_000_000, 100_000, 400)).toEqual({
      width: 400,
      height: 200,
    });
    expect(nextImageSize(300, 300, 10_000_000, 100_000, 400)).toEqual({
      width: 300,
      height: 300,
    });
  });

  it('refuses a detailed logo at its smallest edge instead of blurring it', async () => {
    const sizes: number[] = [];
    installImageMocks({ width: 1_600, height: 1_600, sizes });
    await expect(
      importImageFile({ type: 'image/png' } as File, {
        maxEdge: 1_000,
        minEdge: 400,
        maxBytes: 100_000,
        tooBigMessage: 'That logo is too detailed.',
      }),
    ).rejects.toThrow('That logo is too detailed.');
    expect(sizes).toEqual([1_000, 400]);
  });

  it('still shrinks a logo that fits above its smallest edge', async () => {
    installImageMocks({ width: 1_600, height: 1_600 });
    const result = await importImageFile({ type: 'image/png' } as File, {
      maxEdge: 1_000,
      minEdge: 400,
      maxBytes: 200_000,
    });
    expect(result.widthPx).toBeGreaterThanOrEqual(400);
    expect(result.bytes).toBeLessThanOrEqual(200_000);
    expect(result.downscaled).toBe(true);
  });

  it("gives the caller's advice when an upload cannot fit its budget", async () => {
    installImageMocks();
    await expect(
      importImageFile({ type: 'image/png' } as File, {
        maxEdge: 600,
        maxBytes: 10,
        tooBigMessage: 'Try a simpler transparent PNG.',
      }),
    ).rejects.toThrow('Try a simpler transparent PNG.');
  });
});
