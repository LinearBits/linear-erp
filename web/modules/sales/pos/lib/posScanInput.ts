/**
 * Parsers and browser hardware helpers shared by POS pairing and cashier sign-in:
 * - Numeric pairing code (`1234 5678`)
 * - Pairing URL (`/erp/pos/pair#pair=...` or legacy query links)
 * - NFC pairing payload (`lb-pair:<token>`)
 * - Staff badge QR / NFC / wedge payloads (`lb-badge:<id>`, `?badge=<id>`, raw ID)
 */

/** Extracts the raw pairing token or numeric code from a code, URL, or NFC payload. */
export function parsePairingInput(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  if (trimmed.toLowerCase().startsWith('lb-pair:')) {
    return trimmed.slice('lb-pair:'.length).trim();
  }
  if (trimmed.includes('?') || trimmed.includes('#') || /^https?:\/\//i.test(trimmed)) {
    try {
      const url = new URL(trimmed, 'http://localhost');
      const token =
        new URLSearchParams(url.hash.slice(1)).get('pair') ??
        url.searchParams.get('token') ??
        url.searchParams.get('code');
      if (token && token.trim()) return token.trim();
    } catch {
      // Fall through to raw whitespace stripping below.
    }
  }
  return trimmed.replace(/\s+/g, '');
}

/** Extracts a staff badge id from a raw badge scan, `lb-badge:<id>`, or `?badge=<id>` URL. */
export function parseBadgeScan(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  if (trimmed.toLowerCase().startsWith('lb-badge:')) {
    return trimmed.slice('lb-badge:'.length).trim();
  }
  if (trimmed.includes('?') || /^https?:\/\//i.test(trimmed)) {
    try {
      const url = new URL(trimmed, 'http://localhost');
      const badge = url.searchParams.get('badge') ?? url.searchParams.get('badge_id');
      if (badge && badge.trim()) return badge.trim();
    } catch {
      // Fall through to raw trimmed value.
    }
  }
  return trimmed;
}

interface NdefRecordLike {
  readonly recordType?: string;
  readonly data?: DataView;
}

interface NdefReadingEventLike {
  readonly message?: { readonly records?: readonly NdefRecordLike[] };
}

interface NdefReaderLike {
  scan: (options?: { signal?: AbortSignal }) => Promise<void>;
  write: (payload: string) => Promise<void>;
  onreading: ((event: NdefReadingEventLike) => void) | null;
  onreadingerror: (() => void) | null;
}

type NdefReaderCtor = new () => NdefReaderLike;

function getNdefReader(): NdefReaderCtor | null {
  if (typeof window === 'undefined') return null;
  const ctor = (window as unknown as { NDEFReader?: NdefReaderCtor }).NDEFReader;
  return typeof ctor === 'function' ? ctor : null;
}

export function isWebNfcSupported(): boolean {
  return getNdefReader() !== null;
}

/** Listens for a single NDEF text record tap via Web NFC (Android Chrome). */
export async function readNfcTagOnce(signal: AbortSignal): Promise<string> {
  const Reader = getNdefReader();
  if (!Reader) throw new Error('NFC is not available on this device.');
  const reader = new Reader();
  return new Promise<string>((resolve, reject) => {
    const onAbort = () => reject(new Error('NFC scan cancelled.'));
    signal.addEventListener('abort', onAbort, { once: true });
    reader.onreadingerror = () => {
      signal.removeEventListener('abort', onAbort);
      reject(new Error('Could not read that NFC tag. Hold it steady and try again.'));
    };
    reader.onreading = (event) => {
      signal.removeEventListener('abort', onAbort);
      const records = event.message?.records ?? [];
      const decoder = new TextDecoder();
      for (const rec of records) {
        if (rec.data) {
          const decoded = decoder.decode(rec.data).trim();
          if (decoded) {
            resolve(decoded);
            return;
          }
        }
      }
      reject(new Error('That NFC tag is empty.'));
    };
    void reader.scan({ signal }).catch((err: unknown) => {
      signal.removeEventListener('abort', onAbort);
      reject(err instanceof Error ? err : new Error('Could not start NFC scanning.'));
    });
  });
}

/** Writes a pairing or badge payload onto a blank NFC tag via Web NFC. */
export async function writeNfcTag(payload: string): Promise<void> {
  const Reader = getNdefReader();
  if (!Reader) throw new Error('NFC writing is not available on this device.');
  const reader = new Reader();
  await reader.write(payload);
}
