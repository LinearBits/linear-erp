import { afterEach, describe, expect, it, vi } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';

type FontReadiness = typeof import('./fontReadiness');

const CAIRO = "700 100px 'Cairo', 'Segoe UI', Tahoma, sans-serif";
const OSWALD = "700 100px 'Oswald', 'Arial Narrow', sans-serif";

function fakeFontFaceSet() {
  const loaded = new Set<string>();
  const waiting = new Map<string, Array<{ resolve(): void; reject(error: Error): void }>>();
  const check = vi.fn((font: string, _text?: string) => loaded.has(font));
  const load = vi.fn(
    (font: string, _text?: string) =>
      new Promise<FontFace[]>((resolve, reject) => {
        const list = waiting.get(font) ?? [];
        list.push({ resolve: () => resolve([]), reject });
        waiting.set(font, list);
      }),
  );
  const settle = (font: string, ok: boolean) => {
    if (ok) loaded.add(font);
    for (const entry of waiting.get(font) ?? []) {
      if (ok) entry.resolve();
      else entry.reject(new Error('NetworkError'));
    }
    waiting.delete(font);
  };
  return {
    fonts: { check, load },
    check,
    load,
    arrive: (font: string) => settle(font, true),
    fail: (font: string) => settle(font, false),
  };
}

async function freshModule(document?: object): Promise<FontReadiness> {
  vi.resetModules();
  if (document) vi.stubGlobal('document', document);
  const mod = await import('./fontReadiness');
  const runtime = createAppRuntime();
  return {
    ...mod,
    isFontReady: (font, text, rt = runtime) => mod.isFontReady(font, text, rt),
    loadFonts: (requests, timeoutMs, rt = runtime) => mod.loadFonts(requests, timeoutMs, rt),
    getFontsVersion: (rt = runtime) => mod.getFontsVersion(rt),
    subscribeFonts: (listener, rt = runtime) => mod.subscribeFonts(listener, rt),
  };
}

const settleTimers = () => new Promise((resolve) => setTimeout(resolve, 10));

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('font readiness', () => {
  it('treats text as ready without a font loading API', async () => {
    const withoutDocument = await freshModule();
    expect(withoutDocument.isFontReady(CAIRO, 'عرض')).toBe(true);
    expect(withoutDocument.getFontsVersion()).toBe(0);

    const withoutFonts = await freshModule({});
    expect(withoutFonts.isFontReady(CAIRO, 'عرض')).toBe(true);
  });

  it('reports a loaded face as ready without requesting it', async () => {
    const fake = fakeFontFaceSet();
    fake.arrive(CAIRO);
    const readiness = await freshModule({ fonts: fake.fonts });

    expect(readiness.isFontReady(CAIRO, 'Sale')).toBe(true);
    expect(fake.check).toHaveBeenCalledWith(CAIRO, 'Sale');
    expect(fake.load).not.toHaveBeenCalled();
  });

  it('requests a missing face once and bumps the version when it arrives', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });
    const listener = vi.fn();
    readiness.subscribeFonts(listener);

    expect(readiness.isFontReady(CAIRO, 'عرض')).toBe(false);
    expect(readiness.isFontReady(CAIRO, 'خاص')).toBe(false);
    expect(fake.load).toHaveBeenCalledTimes(1);
    expect(fake.load).toHaveBeenCalledWith(CAIRO, 'عرض');

    await settleTimers();
    expect(readiness.getFontsVersion()).toBe(0);

    fake.arrive(CAIRO);
    await settleTimers();
    expect(readiness.getFontsVersion()).toBe(1);
    expect(listener).toHaveBeenCalledTimes(1);
    expect(readiness.isFontReady(CAIRO, 'عرض')).toBe(true);
  });

  it('requests Latin and Arabic text separately for unicode-range faces', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });

    readiness.isFontReady(CAIRO, 'Sale');
    readiness.isFontReady(CAIRO, 'Price');
    readiness.isFontReady(CAIRO, 'عرض');
    readiness.isFontReady(CAIRO, 'عرض 50%');

    expect(fake.load.mock.calls.map((call) => call[1])).toEqual(['Sale', 'عرض', 'عرض 50%']);
  });

  it('requests each unicode-range subset a text reaches, Latin Extended included', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });

    readiness.isFontReady(OSWALD, 'Sale');
    readiness.isFontReady(OSWALD, 'Żółte');
    readiness.isFontReady(OSWALD, 'Łódź');
    readiness.isFontReady(OSWALD, 'Сок');

    expect(fake.load.mock.calls.map((call) => call[1])).toEqual(['Sale', 'Żółte', 'Сок']);
  });

  it('coalesces loads that settle together into one bump', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });
    const listener = vi.fn();
    readiness.subscribeFonts(listener);

    readiness.isFontReady(CAIRO, 'Sale');
    readiness.isFontReady(OSWALD, 'SALE');
    fake.arrive(CAIRO);
    fake.arrive(OSWALD);
    await settleTimers();

    expect(readiness.getFontsVersion()).toBe(1);
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it('stops waiting on a face that failed to load', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });

    expect(readiness.isFontReady(OSWALD, 'SALE')).toBe(false);
    fake.fail(OSWALD);
    await settleTimers();
    expect(readiness.getFontsVersion()).toBe(1);

    // The fallback is final now: no retries, and no further bumps.
    expect(readiness.isFontReady(OSWALD, 'SALE')).toBe(true);
    await settleTimers();
    expect(fake.load).toHaveBeenCalledTimes(1);
    expect(readiness.getFontsVersion()).toBe(1);
  });

  it('ignores font strings the browser cannot parse', async () => {
    const readiness = await freshModule({
      fonts: {
        check: () => {
          throw new SyntaxError('bad font');
        },
        load: vi.fn(),
      },
    });
    expect(readiness.isFontReady('not a font', 'x')).toBe(true);
  });

  it('stops notifying unsubscribed listeners', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });
    const listener = vi.fn();
    const unsubscribe = readiness.subscribeFonts(listener);
    unsubscribe();

    readiness.isFontReady(CAIRO, 'Sale');
    fake.arrive(CAIRO);
    await settleTimers();

    expect(readiness.getFontsVersion()).toBe(1);
    expect(listener).not.toHaveBeenCalled();
  });
});

describe('export font loading', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('waits for every missing face and bumps the version once it has them', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });
    const listener = vi.fn();
    readiness.subscribeFonts(listener);

    let done = false;
    const pending = readiness
      .loadFonts([
        { font: CAIRO, text: 'عرض' },
        { font: OSWALD, text: '50%' },
      ])
      .then(() => {
        done = true;
      });
    await settleTimers();
    expect(fake.load).toHaveBeenCalledWith(CAIRO, 'عرض');
    expect(fake.load).toHaveBeenCalledWith(OSWALD, '50%');

    fake.arrive(CAIRO);
    await settleTimers();
    expect(done).toBe(false);
    expect(readiness.getFontsVersion()).toBe(0);

    fake.arrive(OSWALD);
    await pending;
    expect(readiness.getFontsVersion()).toBe(1);
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it('requests nothing when every face is already loaded', async () => {
    const fake = fakeFontFaceSet();
    fake.arrive(CAIRO);
    const readiness = await freshModule({ fonts: fake.fonts });

    await readiness.loadFonts([{ font: CAIRO, text: 'عرض' }]);
    expect(fake.load).not.toHaveBeenCalled();
    expect(readiness.getFontsVersion()).toBe(0);
  });

  it('stops waiting after the timeout and draws with the fallback', async () => {
    vi.useFakeTimers();
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });

    let done = false;
    const pending = readiness.loadFonts([{ font: CAIRO, text: 'عرض' }], 1000).then(() => {
      done = true;
    });
    await vi.advanceTimersByTimeAsync(999);
    expect(done).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    await pending;
    expect(readiness.getFontsVersion()).toBe(1);
  });

  it('carries on past a face that fails to load', async () => {
    const fake = fakeFontFaceSet();
    const readiness = await freshModule({ fonts: fake.fonts });
    const pending = readiness.loadFonts([{ font: CAIRO, text: 'عرض' }]);
    await settleTimers();
    fake.fail(CAIRO);
    await expect(pending).resolves.toBeUndefined();
  });

  it('returns at once without a font loading API', async () => {
    const readiness = await freshModule({});
    await expect(readiness.loadFonts([{ font: CAIRO, text: 'عرض' }])).resolves.toBeUndefined();
  });

  it('asks for each face a label draws with, with every character it draws', async () => {
    const readiness = await freshModule();
    const text = (
      fontToken: 'cairo' | 'inter',
      weight: 400 | 700,
      italic: boolean,
      value: string,
    ) => ({
      kind: 'text' as const,
      elementId: value,
      frame: { xMm: 0, yMm: 0, wMm: 50, hMm: 10 },
      lines: [{ runs: [{ text: value, scale: 1, riseP: 0 }], widthMm: 10 }],
      fontToken,
      weight,
      italic,
      sizePt: 20,
      lineHeight: 1,
      color: '#000000',
      align: 'center' as const,
      valign: 'middle' as const,
      letterSpacing: 0,
      rtl: false,
      underline: false,
      opacity: 1,
    });
    const requests = readiness.labelFontRequests([
      {
        widthMm: 60,
        heightMm: 40,
        background: { fill: '#ffffff' },
        warnings: [],
        primitives: [
          text('cairo', 700, false, 'خصم'),
          text('cairo', 700, false, '50٪'),
          text('inter', 400, true, 'Deal'),
          {
            kind: 'modules',
            elementId: 'barcode',
            frame: { xMm: 0, yMm: 20, wMm: 40, hMm: 15 },
            rects: [],
            color: '#000000',
            opacity: 1,
            caption: { text: '123', yMm: 32, sizePt: 8, fontToken: 'inter' },
          },
        ],
      },
    ]);
    expect(requests).toEqual([
      {
        font: "700 16px 'Cairo', 'Segoe UI', Tahoma, sans-serif",
        text: 'خصم50٪',
      },
      {
        font: "italic 400 16px 'PT Inter', 'Inter', system-ui, -apple-system, 'Segoe UI', sans-serif",
        text: 'Deal',
      },
      {
        font: "400 16px 'PT Inter', 'Inter', system-ui, -apple-system, 'Segoe UI', sans-serif",
        text: '123',
      },
    ]);
  });
});
