import { useEffect, useRef, useState } from 'react';
import { CameraIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpDialog } from '@erp/components/ErpDialog';

interface DetectedCode {
  readonly rawValue?: string;
}

interface BarcodeDetectorLike {
  detect: (source: HTMLVideoElement | Blob | ImageBitmap) => Promise<DetectedCode[]>;
}

type BarcodeDetectorCtor = new (options: { formats: string[] }) => BarcodeDetectorLike;

function getBarcodeDetector(): BarcodeDetectorCtor | null {
  if (typeof window === 'undefined') return null;
  const ctor = (window as unknown as { BarcodeDetector?: BarcodeDetectorCtor }).BarcodeDetector;
  return typeof ctor === 'function' ? ctor : null;
}

export function isQrImageSupported(): boolean {
  return getBarcodeDetector() !== null;
}

export async function readQrImage(file: File): Promise<string> {
  const Detector = getBarcodeDetector();
  if (!Detector) throw new Error('Use a pairing code or paste a link instead.');
  if (!file.type.startsWith('image/') || file.size > 10 * 1024 * 1024) {
    throw new Error('Choose a QR image up to 10 MB.');
  }
  const detector = new Detector({ formats: ['qr_code'] });
  const bitmap = typeof createImageBitmap === 'function' ? await createImageBitmap(file) : null;
  try {
    const codes = await detector.detect(bitmap ?? file);
    const value = codes[0]?.rawValue?.trim();
    if (!value || codes.length !== 1) {
      throw new Error('Choose an image with exactly one pairing QR code.');
    }
    return value;
  } finally {
    bitmap?.close();
  }
}

export function isCameraScannerSupported(): boolean {
  return (
    typeof navigator !== 'undefined' &&
    Boolean(navigator.mediaDevices?.getUserMedia) &&
    getBarcodeDetector() !== null
  );
}

function startBarcodeCameraScanner(
  Detector: BarcodeDetectorCtor,
  videoRef: React.RefObject<HTMLVideoElement | null>,
  firedRef: React.RefObject<boolean>,
  callbacks: {
    onStatus: (status: 'starting' | 'scanning' | 'unsupported' | 'error') => void;
    onMessage: (message: string) => void;
    onDetected: (value: string) => void;
  },
): () => void {
  let active = true;
  let timer = 0;
  let stream: MediaStream | null = null;
  const detector = new Detector({ formats: ['qr_code', 'code_128', 'ean_13', 'code_39'] });

  const stop = () => {
    active = false;
    window.clearTimeout(timer);
    stream?.getTracks().forEach((t) => t.stop());
  };

  const tick = async () => {
    if (!active || firedRef.current) return;
    const video = videoRef.current;
    if (video && video.readyState >= 2) {
      try {
        const found = await detector.detect(video);
        const value = found.find(
          (f) => typeof f.rawValue === 'string' && f.rawValue.trim() !== '',
        )?.rawValue;
        if (active && value && !firedRef.current) {
          firedRef.current = true;
          stop();
          callbacks.onDetected(value.trim());
          return;
        }
      } catch {
        // Ignore single-frame decode errors and keep polling.
      }
    }
    if (active) timer = window.setTimeout(() => void tick(), 220);
  };

  void navigator.mediaDevices
    .getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false })
    .then((media) => {
      if (!active) {
        media.getTracks().forEach((t) => t.stop());
        return;
      }
      stream = media;
      if (videoRef.current) {
        videoRef.current.srcObject = media;
        void videoRef.current.play().catch(() => undefined);
      }
      callbacks.onStatus('scanning');
      timer = window.setTimeout(() => void tick(), 250);
    })
    .catch((err: unknown) => {
      if (!active) return;
      callbacks.onStatus('error');
      callbacks.onMessage(
        err instanceof Error && err.message
          ? `Could not open the camera: ${err.message}`
          : 'Camera access was blocked. Allow camera permission or type the code instead.',
      );
    });

  return stop;
}

/**
 * Live camera QR / barcode scanner sheet using the native `BarcodeDetector` API.
 * Falls back cleanly with an actionable hint when the browser lacks camera or
 * BarcodeDetector support (USB/Bluetooth wedge scanners still work automatically).
 */
export function QrCodeScannerSheet({
  title,
  hint,
  onDetected,
  onClose,
}: {
  readonly title: string;
  readonly hint: string;
  readonly onDetected: (rawValue: string) => void;
  readonly onClose: () => void;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [status, setStatus] = useState<'starting' | 'scanning' | 'unsupported' | 'error'>(
    'starting',
  );
  const [message, setMessage] = useState<string>('');
  const firedRef = useRef(false);
  // Callers pass a new function each render; that must not restart the camera.
  const onDetectedRef = useRef(onDetected);
  onDetectedRef.current = onDetected;

  useEffect(() => {
    const Detector = getBarcodeDetector();
    if (!Detector || !navigator.mediaDevices?.getUserMedia) {
      setStatus('unsupported');
      setMessage(
        'Camera scanning is not available in this browser. Use a handheld scanner, tap an NFC card, or type the code.',
      );
      return undefined;
    }

    return startBarcodeCameraScanner(Detector, videoRef, firedRef, {
      onStatus: setStatus,
      onMessage: setMessage,
      onDetected: (value) => onDetectedRef.current(value),
    });
  }, []);

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      title={title}
      subtitle={hint}
      footer={
        <Btn variant="quiet" onClick={onClose}>
          Close
        </Btn>
      }
    >
      <div className="space-y-3">
        {status === 'unsupported' || status === 'error' ? (
          <div className="flex flex-col items-center gap-2 rounded-[var(--radius)] border border-border-default bg-surface-100 p-6 text-center">
            <CameraIcon aria-hidden="true" className="size-6 text-ink3" />
            <p className={cn(chromeText.sm, 'text-ink2')}>{message}</p>
          </div>
        ) : (
          <div className="relative overflow-hidden rounded-[var(--radius)] border border-border-default bg-black">
            <video ref={videoRef} playsInline muted className="aspect-video w-full object-cover" />
            <div
              aria-hidden="true"
              className="pointer-events-none absolute inset-8 rounded-[var(--radius)] border-2 border-accent/80 shadow-[0_0_0_9999px_rgba(0,0,0,0.35)]"
            />
            <p
              role="status"
              className="absolute inset-x-0 bottom-0 bg-black/70 px-3 py-1.5 text-center font-mono text-[12px] text-white"
            >
              {status === 'starting'
                ? 'Opening camera…'
                : 'Point the camera at the QR or badge code'}
            </p>
          </div>
        )}
      </div>
    </ErpDialog>
  );
}
