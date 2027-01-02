import { useEffect, useId, useRef, useState, type FormEvent, type RefObject } from 'react';
import { CameraIcon, ScanBarcodeIcon } from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';
import { ErpDialog } from './ErpDialog';

interface DetectedCode {
  readonly rawValue?: string;
}

interface BarcodeDetectorLike {
  detect: (source: HTMLVideoElement | Blob | ImageBitmap) => Promise<DetectedCode[]>;
}

type BarcodeDetectorCtor = new (options: { formats: string[] }) => BarcodeDetectorLike;

const SCAN_FORMATS = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'code_128', 'code_39', 'itf', 'qr_code'];

function getBarcodeDetector(): BarcodeDetectorCtor | null {
  if (typeof window === 'undefined') return null;
  const ctor = (window as unknown as { BarcodeDetector?: BarcodeDetectorCtor }).BarcodeDetector;
  return typeof ctor === 'function' ? ctor : null;
}

function startCameraBarcodeSession(
  Detector: BarcodeDetectorCtor,
  videoRef: RefObject<HTMLVideoElement | null>,
  firedRef: RefObject<boolean>,
  callbacks: {
    readonly onStatus: (status: 'starting' | 'scanning' | 'unavailable' | 'error') => void;
    readonly onMessage: (message: string) => void;
    readonly onDetected: (value: string) => void;
  },
): () => void {
  let running = true;
  let timer = 0;
  let stream: MediaStream | null = null;
  const detector = new Detector({ formats: SCAN_FORMATS });

  const stop = () => {
    running = false;
    window.clearTimeout(timer);
    stream?.getTracks().forEach((t) => t.stop());
  };

  const tick = async () => {
    if (!running || firedRef.current) return;
    const video = videoRef.current;
    if (video && video.readyState >= 2) {
      try {
        const found = await detector.detect(video);
        const value = found.find(
          (f) => typeof f.rawValue === 'string' && f.rawValue.trim() !== '',
        )?.rawValue;
        if (running && value && !firedRef.current) {
          firedRef.current = true;
          stop();
          callbacks.onDetected(value.trim());
          return;
        }
      } catch {
        // Keep polling on transient frame decode misses.
      }
    }
    if (running) timer = window.setTimeout(() => void tick(), 220);
  };

  callbacks.onStatus('starting');
  void navigator.mediaDevices
    .getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false })
    .then((media) => {
      if (!running) {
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
      if (!running) return;
      callbacks.onStatus('error');
      callbacks.onMessage(
        err instanceof Error && err.message
          ? `Camera unavailable: ${err.message}`
          : 'Camera access was blocked. Use a handheld scanner or enter the code below.',
      );
    });

  return stop;
}

/**
 * Universal ERP barcode scanner dialog: combines live camera detection (when
 * supported) with an auto-focused USB/Bluetooth wedge & manual code input so
 * scanning works on every device across POS, Sales, Inventory, and Returns.
 */
export function BarcodeScanDialog({
  open,
  title = 'Scan barcode',
  hint = 'Point the camera at a barcode, scan with a handheld scanner, or type a code.',
  placeholder = 'Scan or type barcode, SKU, or document number…',
  onScanned,
  onClose,
}: {
  readonly open: boolean;
  readonly title?: string | undefined;
  readonly hint?: string | undefined;
  readonly placeholder?: string | undefined;
  readonly onScanned: (code: string) => void;
  readonly onClose: () => void;
}) {
  const inputId = useId();
  const videoRef = useRef<HTMLVideoElement>(null);
  const firedRef = useRef(false);
  const onScannedRef = useRef(onScanned);
  onScannedRef.current = onScanned;
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  const [code, setCode] = useState('');
  const [cameraActive, setCameraActive] = useState(false);
  const [cameraStatus, setCameraStatus] = useState<
    'idle' | 'starting' | 'scanning' | 'unavailable' | 'error'
  >('idle');
  const [cameraMessage, setCameraMessage] = useState('');

  useEffect(() => {
    if (!open) {
      setCode('');
      setCameraActive(false);
      setCameraStatus('idle');
      setCameraMessage('');
      firedRef.current = false;
    }
  }, [open]);

  useEffect(() => {
    if (!open || !cameraActive) return undefined;
    const Detector = getBarcodeDetector();
    if (!Detector || !navigator.mediaDevices?.getUserMedia) {
      setCameraStatus('unavailable');
      setCameraMessage(
        'Camera barcode scanning is not available in this browser. Use a handheld scanner or type the code below.',
      );
      return undefined;
    }
    firedRef.current = false;
    return startCameraBarcodeSession(Detector, videoRef, firedRef, {
      onStatus: setCameraStatus,
      onMessage: setCameraMessage,
      onDetected: (value) => {
        onScannedRef.current(value);
        onCloseRef.current();
      },
    });
  }, [open, cameraActive]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const trimmed = code.trim();
    if (!trimmed) return;
    onScanned(trimmed);
    onClose();
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      hue="emerald"
      title={title}
      subtitle={hint}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <ScanBarcodeIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          <Btn
            size="sm"
            variant="ghost"
            icon={<CameraIcon className="size-3.5" />}
            onClick={() => setCameraActive((v) => !v)}
          >
            {cameraActive ? 'Hide camera' : 'Use camera'}
          </Btn>
          <Btn size="sm" variant="quiet" onClick={onClose}>
            Close
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <form onSubmit={submit} className="flex items-center gap-2">
          <div className="relative flex-1">
            <ScanBarcodeIcon
              aria-hidden="true"
              className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-[var(--eh-ink)]"
            />
            <TextInput
              id={inputId}
              name="barcode_scan_input"
              autoFocus
              autoComplete="off"
              spellCheck={false}
              data-pos-scan=""
              placeholder={placeholder}
              aria-label="Barcode input"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className="ps-9 font-mono"
            />
          </div>
          <Btn size="sm" variant="primary" type="submit" disabled={!code.trim()}>
            Scan
          </Btn>
        </form>

        {cameraActive &&
          (cameraStatus === 'unavailable' || cameraStatus === 'error' ? (
            <div className="flex flex-col items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2/60 p-5 text-center">
              <CameraIcon aria-hidden="true" className="size-6 text-ink3" />
              <p className={cn(chromeText.sm, 'm-0 text-ink2')}>{cameraMessage}</p>
            </div>
          ) : (
            <div className="relative overflow-hidden rounded-[var(--radius)] border border-edge bg-black shadow-sm">
              <video
                ref={videoRef}
                playsInline
                muted
                className="aspect-video w-full object-cover"
              />
              <div
                aria-hidden="true"
                className="pointer-events-none absolute inset-8 rounded-[var(--radius)] border-2 border-accent/80 shadow-[0_0_0_9999px_rgba(0,0,0,0.35)]"
              />
              <p
                role="status"
                className="absolute inset-x-0 bottom-0 m-0 bg-black/75 px-3 py-1.5 text-center font-mono text-xs text-white"
              >
                {cameraStatus === 'starting' ? 'Opening camera…' : 'Align barcode inside the frame'}
              </p>
            </div>
          ))}

        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          Supports EAN-13, EAN-8, UPC, Code 128, Code 39, scale weight barcodes, customer cards,
          coupons, and receipt numbers.
        </p>
      </div>
    </ErpDialog>
  );
}

/**
 * Compact elevated barcode scanner trigger button that opens `BarcodeScanDialog`
 * anywhere in the ERP (POS, Sales Composer, Inventory, Returns, Price Check).
 */
export function BarcodeScanButton({
  onScanned,
  label = 'Scan',
  title = 'Scan barcode',
  hint,
  placeholder,
  size = 'xs',
  variant = 'ghost',
  className,
}: {
  readonly onScanned: (code: string) => void;
  readonly label?: string | undefined;
  readonly title?: string | undefined;
  readonly hint?: string | undefined;
  readonly placeholder?: string | undefined;
  readonly size?: 'xs' | 'sm' | undefined;
  readonly variant?: 'ghost' | 'primary' | 'quiet' | undefined;
  readonly className?: string | undefined;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Btn
        type="button"
        size={size}
        variant={variant}
        icon={<ScanBarcodeIcon className="size-3.5" />}
        title={title}
        aria-label={label || title}
        onClick={() => setOpen(true)}
        className={className}
      >
        {label}
      </Btn>
      {open && (
        <BarcodeScanDialog
          open
          title={title}
          hint={hint}
          placeholder={placeholder}
          onScanned={onScanned}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}
