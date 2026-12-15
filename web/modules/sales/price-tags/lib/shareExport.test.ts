import { describe, expect, it, vi } from 'vitest';
import {
  CLIPBOARD_IMAGE_MIME,
  browserShareEnvironment,
  canCopyImage,
  canShareFiles,
  copyImageBlob,
  describeCopyError,
  describeShareError,
  fileFromBlob,
  isAbortError,
  shareFiles,
  type ShareEnvironment,
} from './shareExport';

function domError(name: string, message = name): Error {
  const error = new Error(message);
  error.name = name;
  return error;
}

class FakeClipboardItem {
  static supports?: ((type: string) => boolean) | undefined;
  constructor(readonly items: Record<string, Blob | Promise<Blob>>) {}
}

function clipboardEnv(
  write: (items: unknown[]) => Promise<void> = async () => undefined,
  extra: Partial<ShareEnvironment> = {},
): ShareEnvironment & { write: ReturnType<typeof vi.fn> } {
  const spy = vi.fn(write);
  return {
    navigator: { clipboard: { write: spy } },
    ClipboardItem: FakeClipboardItem,
    isSecureContext: true,
    ...extra,
    write: spy,
  };
}

const png = () => new Blob(['png'], { type: CLIPBOARD_IMAGE_MIME });

describe('canCopyImage', () => {
  it('needs ClipboardItem and clipboard.write', () => {
    expect(canCopyImage(clipboardEnv())).toBe(true);
    expect(canCopyImage({ ...clipboardEnv(), ClipboardItem: undefined })).toBe(false);
    expect(canCopyImage({ ...clipboardEnv(), navigator: {} })).toBe(false);
    expect(canCopyImage({ ...clipboardEnv(), navigator: { clipboard: {} } })).toBe(false);
    expect(canCopyImage({ ...clipboardEnv(), navigator: null })).toBe(false);
    expect(canCopyImage({})).toBe(false);
  });

  it('is off on an insecure page even if the API leaks through', () => {
    expect(canCopyImage({ ...clipboardEnv(), isSecureContext: false })).toBe(false);
    expect(canCopyImage({ ...clipboardEnv(), isSecureContext: undefined })).toBe(true);
  });

  it('asks ClipboardItem.supports about PNG where the browser has it', () => {
    class Supports extends FakeClipboardItem {}
    const env = { ...clipboardEnv(), ClipboardItem: Supports };
    Supports.supports = (type) => type === 'image/png';
    expect(canCopyImage(env)).toBe(true);
    Supports.supports = () => false;
    expect(canCopyImage(env)).toBe(false);
    Supports.supports = () => {
      throw new Error('boom');
    };
    expect(canCopyImage(env)).toBe(false);
  });

  it('reads the real browser globals without throwing in node', () => {
    const env = browserShareEnvironment();
    expect(env).toHaveProperty('navigator');
    expect(typeof canCopyImage()).toBe('boolean');
  });
});

describe('copyImageBlob', () => {
  it('writes one PNG item and reports it copied', async () => {
    const env = clipboardEnv();
    const blob = png();
    await expect(copyImageBlob(blob, env)).resolves.toEqual({
      status: 'copied',
    });
    expect(env.write).toHaveBeenCalledTimes(1);
    const [items] = env.write.mock.calls[0] as [FakeClipboardItem[]];
    expect(items).toHaveLength(1);
    expect(Object.keys(items[0]!.items)).toEqual(['image/png']);
    await expect(items[0]!.items['image/png']).resolves.toBe(blob);
  });

  it('starts the clipboard write before a slow render finishes', async () => {
    const env = clipboardEnv(async (items) => {
      await (items[0] as FakeClipboardItem).items['image/png'];
    });
    let finish!: (blob: Blob) => void;
    const render = new Promise<Blob>((resolve) => {
      finish = resolve;
    });

    const pending = copyImageBlob(render, env);
    expect(env.write).toHaveBeenCalledTimes(1);

    finish(png());
    await expect(pending).resolves.toEqual({ status: 'copied' });
  });

  it('falls back to a resolved blob where ClipboardItem rejects promises', async () => {
    const seen: unknown[] = [];
    class NoPromises {
      constructor(items: Record<string, unknown>) {
        const value = items['image/png'];
        if (value instanceof Promise) throw new TypeError('no promises');
        seen.push(value);
      }
    }
    const env = { ...clipboardEnv(), ClipboardItem: NoPromises };
    const blob = png();
    await expect(copyImageBlob(Promise.resolve(blob), env)).resolves.toEqual({
      status: 'copied',
    });
    expect(seen).toEqual([blob]);
  });

  it('reports unsupported without touching the clipboard', async () => {
    const env = { ...clipboardEnv(), ClipboardItem: undefined };
    const outcome = await copyImageBlob(png(), env);
    expect(outcome.status).toBe('unsupported');
    expect(outcome).toHaveProperty('message', 'This browser can’t copy images to the clipboard.');
  });

  it('maps a blocked clipboard to a next step', async () => {
    const env = clipboardEnv(async () => {
      throw domError('NotAllowedError', 'Document is not focused.');
    });
    const outcome = await copyImageBlob(png(), env);
    expect(outcome).toMatchObject({ status: 'failed', reason: 'blocked' });
    expect(outcome).toHaveProperty('message', expect.stringContaining('allow clipboard access'));
  });

  it('blames the render, not the clipboard, when the image fails to draw', async () => {
    const env = clipboardEnv(async (items) => {
      await (items[0] as FakeClipboardItem).items['image/png'];
    });
    const outcome = await copyImageBlob(
      Promise.reject(new Error('A photo couldn’t be loaded')),
      env,
    );
    expect(outcome).toEqual({
      status: 'failed',
      reason: 'render',
      message: 'A photo couldn’t be loaded',
    });
  });

  it('refuses non-PNG bytes rather than mislabel them', async () => {
    const env = clipboardEnv(async (items) => {
      await (items[0] as FakeClipboardItem).items['image/png'];
    });
    const outcome = await copyImageBlob(new Blob(['jpg'], { type: 'image/jpeg' }), env);
    expect(outcome).toMatchObject({ status: 'failed', reason: 'render' });
  });
});

describe('describeCopyError', () => {
  it('names each browser failure', () => {
    expect(describeCopyError(domError('SecurityError')).reason).toBe('insecure');
    expect(describeCopyError(domError('NotSupportedError')).reason).toBe('unsupported');
    expect(describeCopyError(domError('DataError')).reason).toBe('unsupported');
    expect(describeCopyError('weird')).toEqual({
      reason: 'unknown',
      message: 'The image couldn’t be copied. Try again.',
    });
  });
});

describe('fileFromBlob', () => {
  it('keeps the bytes, name and type', async () => {
    const file = fileFromBlob(png(), 'sale-design.png', 1234);
    expect(file).not.toBeNull();
    expect(file!.name).toBe('sale-design.png');
    expect(file!.type).toBe('image/png');
    expect(file!.lastModified).toBe(1234);
    expect(await file!.text()).toBe('png');
  });
});

describe('canShareFiles', () => {
  const file = () => new File(['pdf'], 'sheet.pdf', { type: 'application/pdf' });

  it('needs share, canShare and a yes from canShare', () => {
    const canShare = vi.fn(() => true);
    const env: ShareEnvironment = {
      navigator: { share: async () => undefined, canShare },
    };
    const files = [file()];
    expect(canShareFiles(files, env)).toBe(true);
    expect(canShare).toHaveBeenCalledWith({ files });

    expect(
      canShareFiles(files, {
        navigator: { share: async () => undefined, canShare: () => false },
      }),
    ).toBe(false);
    expect(canShareFiles(files, { navigator: { canShare } })).toBe(false);
    expect(canShareFiles(files, { navigator: { share: async () => undefined } })).toBe(false);
    expect(canShareFiles(files, { navigator: null })).toBe(false);
    expect(canShareFiles([], env)).toBe(false);
  });

  it('treats a throwing canShare as no', () => {
    expect(
      canShareFiles([file()], {
        navigator: {
          share: async () => undefined,
          canShare: () => {
            throw new TypeError('bad data');
          },
        },
      }),
    ).toBe(false);
  });
});

describe('shareFiles', () => {
  const file = new File(['png'], 'design.png', { type: 'image/png' });
  const shareEnv = (share: (data: ShareData) => Promise<void>) => {
    const spy = vi.fn(share);
    return {
      spy,
      env: { navigator: { share: spy, canShare: () => true } },
    };
  };

  it('hands the files and title to the share sheet synchronously', async () => {
    const { spy, env } = shareEnv(async () => undefined);
    const pending = shareFiles([file], { title: 'Olive oil · Summer' }, env);
    expect(spy).toHaveBeenCalledWith({
      files: [file],
      title: 'Olive oil · Summer',
    });
    await expect(pending).resolves.toEqual({ status: 'shared' });
  });

  it('passes text only when given', async () => {
    const { spy, env } = shareEnv(async () => undefined);
    await shareFiles([file], { title: 'T', text: 'Now 20% off' }, env);
    expect(spy).toHaveBeenCalledWith({
      files: [file],
      title: 'T',
      text: 'Now 20% off',
    });
  });

  it('stays silent when the sheet is dismissed', async () => {
    const { env } = shareEnv(async () => {
      throw domError('AbortError', 'Share canceled');
    });
    await expect(shareFiles([file], {}, env)).resolves.toEqual({
      status: 'cancelled',
    });
  });

  it('reports other failures with a readable message', async () => {
    const { env } = shareEnv(async () => {
      throw domError('NotAllowedError');
    });
    await expect(shareFiles([file], {}, env)).resolves.toEqual({
      status: 'failed',
      message: 'The browser didn’t allow sharing. Press Share… again.',
    });
    const throwing = {
      navigator: {
        canShare: () => true,
        share: () => {
          throw domError('DataError');
        },
      },
    };
    await expect(shareFiles([file], {}, throwing)).resolves.toEqual({
      status: 'failed',
      message: 'This file can’t be shared from this browser.',
    });
  });

  it("never calls share where files can't be shared", async () => {
    const spy = vi.fn(async () => undefined);
    const env = { navigator: { share: spy, canShare: () => false } };
    await expect(shareFiles([file], {}, env)).resolves.toEqual({
      status: 'unsupported',
    });
    expect(spy).not.toHaveBeenCalled();
  });
});

describe('error helpers', () => {
  it('recognises an AbortError by name', () => {
    expect(isAbortError(domError('AbortError'))).toBe(true);
    expect(isAbortError(domError('NotAllowedError'))).toBe(false);
    expect(isAbortError(null)).toBe(false);
    expect(isAbortError('AbortError')).toBe(false);
  });

  it('has a default share message', () => {
    expect(describeShareError(new Error('x'))).toBe('Sharing didn’t work.');
  });
});
