import { afterEach, describe, expect, it, vi } from 'vitest';
import { openPrintWindow, printPdfBlob, slugify, timestampSuffix } from './download';

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('slugify', () => {
  it('lowercases and hyphenates', () => {
    expect(slugify('Fresh Milk 1L!')).toBe('fresh-milk-1l');
  });

  it('strips diacritics via NFKD', () => {
    expect(slugify('Crème Brûlée Étiquette')).toBe('creme-brulee-etiquette');
  });

  it('collapses runs of separators', () => {
    expect(slugify('a --- b__c   d')).toBe('a-b-c-d');
  });

  it('keeps Arabic-only input instead of falling back', () => {
    expect(slugify('جبنة بيضاء')).toBe('جبنة-بيضاء');
  });

  it('keeps Arabic-Indic digits and the marks that build a letter', () => {
    expect(slugify('أرز بسمتي ١ كجم')).toBe('أرز-بسمتي-١-كجم');
    expect(slugify('مُحَمَّد')).toBe('مُحَمَّد');
    expect(slugify('नमस्ते')).toBe('नमस्ते');
  });

  it('keeps both halves of mixed Arabic input without dashes at the edges', () => {
    const slug = slugify('عرض Summer Dress خاص');
    expect(slug).toBe('عرض-summer-dress-خاص');
    expect(slug.startsWith('-')).toBe(false);
    expect(slug.endsWith('-')).toBe(false);
  });

  it('strips path separators, Windows-hostile punctuation and bidi controls', () => {
    expect(slugify('../etc:pa*ss?"<>|\\wd')).toBe('etc-pa-ss-wd');
    expect(slugify('‮عصير‏ برتقال')).toBe('عصير-برتقال');
    expect(slugify('عصير/برتقال')).not.toMatch(/[/\\]/);
  });

  it('caps by code point so an astral letter is never cut in half', () => {
    const slug = slugify('𠮷'.repeat(60));
    expect([...slug]).toHaveLength(56);
    expect(() => encodeURIComponent(slug)).not.toThrow();
  });

  it('uses the custom fallback when everything is stripped', () => {
    expect(slugify('   ***   ', 'sheet')).toBe('sheet');
  });

  it('caps the slug at 56 characters without a trailing dash', () => {
    const slug = slugify(`${'a'.repeat(55)} ${'b'.repeat(20)}`);
    expect(slug.length).toBeLessThanOrEqual(56);
    expect(slug.endsWith('-')).toBe(false);
  });

  it('returns the fallback for the empty string', () => {
    expect(slugify('')).toBe('label');
  });
});

describe('timestampSuffix', () => {
  it('formats as YYYYMMDD-HHmm', () => {
    expect(timestampSuffix(new Date(2026, 6, 27, 20, 5))).toBe('20260727-2005');
  });

  it('pads single-digit months, days, hours and minutes', () => {
    expect(timestampSuffix(new Date(2026, 0, 3, 4, 7))).toBe('20260103-0407');
  });
});

function printTarget(print: () => void = vi.fn()) {
  const frameListeners = new Map<string, EventListener>();
  const frameWindowListeners = new Map<string, EventListener>();
  const targetListeners = new Map<string, EventListener>();
  const frameWindow = {
    addEventListener: vi.fn((type: string, listener: EventListenerOrEventListenerObject) => {
      if (typeof listener === 'function') frameWindowListeners.set(type, listener);
    }),
    focus: vi.fn(),
    print,
  } as unknown as Window;
  const frame = {
    addEventListener: vi.fn((type: string, listener: EventListenerOrEventListenerObject) => {
      if (typeof listener === 'function') frameListeners.set(type, listener);
    }),
    contentWindow: frameWindow,
    src: '',
    style: { cssText: '' },
    title: '',
  } as unknown as HTMLIFrameElement;
  const body = {
    appendChild: vi.fn(),
    replaceChildren: vi.fn(),
    style: { cssText: '' },
  };
  const target = {
    addEventListener: vi.fn((type: string, listener: EventListenerOrEventListenerObject) => {
      if (typeof listener === 'function') targetListeners.set(type, listener);
    }),
    close: vi.fn(),
    closed: false,
    document: {
      body,
      createElement: vi.fn(() => frame),
      title: '',
    },
  } as unknown as Window;
  return {
    body,
    frame,
    frameListeners,
    frameWindow,
    frameWindowListeners,
    target,
    targetListeners,
  };
}

describe('PDF printing', () => {
  it('reports a blocked print window', () => {
    vi.stubGlobal('window', { open: vi.fn(() => null) });

    expect(openPrintWindow()).toBeNull();
  });

  it('loads the PDF before printing and revokes its URL after print', async () => {
    const fixture = printTarget();
    const createUrl = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:pdf-preview');
    const revokeUrl = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined);

    const result = printPdfBlob(fixture.target, new Blob(['pdf'], { type: 'application/pdf' }));

    expect(fixture.frame.src).toBe('blob:pdf-preview');
    expect(fixture.frameWindow.print).not.toHaveBeenCalled();
    fixture.frameListeners.get('load')?.({} as Event);
    await result;
    expect(createUrl).toHaveBeenCalledOnce();
    expect(fixture.frameWindow.focus).toHaveBeenCalledOnce();
    expect(fixture.frameWindow.print).toHaveBeenCalledOnce();
    expect(revokeUrl).not.toHaveBeenCalled();

    fixture.frameWindowListeners.get('afterprint')?.({} as Event);
    expect(revokeUrl).toHaveBeenCalledWith('blob:pdf-preview');
    expect(fixture.target.close).toHaveBeenCalledOnce();
  });

  it('revokes the PDF URL when printing fails', async () => {
    const fixture = printTarget(() => {
      throw new Error('Printing is unavailable');
    });
    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:failed-preview');
    const revokeUrl = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined);

    const result = printPdfBlob(fixture.target, new Blob(['pdf'], { type: 'application/pdf' }));
    fixture.frameListeners.get('load')?.({} as Event);

    await expect(result).rejects.toThrow('Printing is unavailable');
    expect(revokeUrl).toHaveBeenCalledWith('blob:failed-preview');
  });
});
