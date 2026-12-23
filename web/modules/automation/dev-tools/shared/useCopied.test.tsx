// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const sdk = vi.hoisted(() => ({ announce: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce: sdk.announce,
}));

import { useCopied } from './useCopied';

function CopyButton() {
  const { copied, copy } = useCopied();
  return (
    <button tabIndex={0} type="button" onClick={() => copy('value', 'hero')}>
      {copied === 'hero' ? 'Copied' : 'Copy'}
    </button>
  );
}

function stubClipboard(writeText: ((text: string) => Promise<void>) | undefined) {
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: writeText ? { writeText } : undefined,
  });
}

describe('useCopied', () => {
  const original = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
  afterEach(() => {
    cleanup();
    sdk.announce.mockReset();
    if (original) Object.defineProperty(navigator, 'clipboard', original);
  });

  it('ticks the control and announces the copy', async () => {
    const writeText = vi.fn(() => Promise.resolve());
    stubClipboard(writeText);
    render(<CopyButton />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }));
    });
    expect(writeText).toHaveBeenCalledWith('value');
    expect(screen.getByRole('button', { name: 'Copied' })).toBeTruthy();
    expect(sdk.announce).toHaveBeenCalledWith('Copied to the clipboard.');
  });

  it('drops the tick and says how to copy by hand when the browser refuses', async () => {
    stubClipboard(() => Promise.reject(new Error('denied')));
    render(<CopyButton />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }));
    });
    expect(screen.getByRole('button', { name: 'Copy' })).toBeTruthy();
    expect(sdk.announce).toHaveBeenCalledWith(
      'Could not copy. Select the text and copy it by hand.',
    );
  });

  it('treats a browser without the clipboard API as a refused copy', () => {
    stubClipboard(undefined);
    render(<CopyButton />);
    fireEvent.click(screen.getByRole('button', { name: 'Copy' }));
    expect(screen.getByRole('button', { name: 'Copy' })).toBeTruthy();
    expect(sdk.announce).toHaveBeenCalledTimes(1);
  });
});
