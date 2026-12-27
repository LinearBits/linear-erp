// @vitest-environment happy-dom
import { act, cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { QrCodeScannerSheet } from './QrCodeScannerSheet';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('QrCodeScannerSheet', () => {
  it('opens the camera once, however often its screen renders again', async () => {
    const getUserMedia = vi.fn(() => new Promise<MediaStream>(() => undefined));
    vi.stubGlobal('BarcodeDetector', class {});
    vi.stubGlobal('navigator', { ...navigator, mediaDevices: { getUserMedia } });
    const sheet = () => (
      <QrCodeScannerSheet
        title="Scan"
        hint="Point the camera at the code"
        onDetected={() => undefined}
        onClose={() => undefined}
      />
    );
    const view = render(sheet());
    await act(async () => view.rerender(sheet()));
    await act(async () => view.rerender(sheet()));
    expect(getUserMedia).toHaveBeenCalledOnce();
  });
});
