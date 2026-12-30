import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { num } from '@erp/kit/salesAnalytics';
import { parsePairingInput } from './posScanInput';

export type PairingMethod = 'numeric' | 'qr' | 'nfc';

export interface PairingLink {
  readonly linkId: string;
  readonly method: PairingMethod;
  readonly pairingToken: string;
  readonly code: string;
  readonly qrUrl: string;
  readonly nfcPayload: string;
  readonly expiresInSeconds: number;
}

function asRecord(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : null;
}

/** Full origin-qualified URL a phone/tablet opens to claim a QR pairing token. */
export function pairingAbsoluteUrl(qrUrl: string, token: string): string {
  // Fragments stay out of the HTTP request when the device opens the link.
  const path = `/erp/pos/pair#pair=${encodeURIComponent(token || parsePairingInput(qrUrl))}`;
  if (typeof window === 'undefined') return path;
  return `${window.location.origin}${path}`;
}

/** Generates a one-time pairing credential using numeric code, QR URL, or NFC payload. */
export async function generatePairingLink(input: {
  readonly registerId: string;
  readonly registerName: string;
  readonly label: string;
  readonly method: PairingMethod;
}): Promise<PairingLink> {
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/auth/device-link/generate', {
      method: 'POST',
      body: {
        register_id: input.registerId,
        register_name: input.registerName,
        method: input.method,
        ...(input.label.trim() ? { label: input.label.trim() } : {}),
      },
    }),
  );
  const display = asRecord(res?.['display']);
  const linkId = String(res?.['link_id'] ?? '');
  const pairingToken = String(res?.['pairing_token'] ?? '');
  const code = String(display?.['numeric_code'] ?? res?.['numeric_code'] ?? '');
  const qrUrl = String(display?.['qr_url'] ?? res?.['qr_url'] ?? '');
  const nfcPayload = String(display?.['nfc_payload'] ?? res?.['nfc_payload'] ?? '');
  if (!linkId) throw new Error('The server did not return a pairing link.');
  if (input.method === 'numeric' && !code) {
    throw new Error('The server did not return a pairing code.');
  }
  if (input.method === 'qr' && !qrUrl && !pairingToken) {
    throw new Error('The server did not return a QR pairing URL.');
  }
  if (input.method === 'nfc' && !nfcPayload && !pairingToken) {
    throw new Error('The server did not return an NFC pairing payload.');
  }
  return {
    linkId,
    method: input.method,
    pairingToken,
    code,
    qrUrl: qrUrl || (pairingToken ? `/pos/pair?token=${encodeURIComponent(pairingToken)}` : ''),
    nfcPayload: nfcPayload || (pairingToken ? `lb-pair:${pairingToken}` : ''),
    expiresInSeconds: num(res?.['expires_in_seconds']),
  };
}

/** Directly binds the current browser to a register using the signed-in admin session. */
export async function bindDeviceDirectly(input: {
  readonly registerId: string;
  readonly label?: string | undefined;
  readonly fingerprint?: Record<string, string | number> | undefined;
}): Promise<{ readonly deviceId: string; readonly expiresAt: number }> {
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/pos/device/bind', {
      method: 'POST',
      body: {
        register_id: input.registerId,
        ...(input.label?.trim() ? { label: input.label.trim() } : {}),
        ...(input.fingerprint ? { fingerprint: input.fingerprint } : {}),
      },
    }),
  );
  const deviceId = String(res?.['device_id'] ?? '');
  if (!deviceId) throw new Error('The server did not bind this device.');
  return { deviceId, expiresAt: num(res?.['expires_at']) };
}

export type PairingMode = 'both' | 'code_only' | 'admin_only';

export interface PosSecurityPolicy {
  readonly pairingMode: PairingMode;
  readonly deviceTtlDays: number;
  readonly allowedCidrs: readonly string[];
  readonly fingerprintRequired: boolean;
}

function normalizePairingMode(value: unknown): PairingMode {
  if (value === 'code_only' || value === 'admin_only') return value;
  return 'both';
}

export async function fetchPosSecurityPolicy(signal?: AbortSignal): Promise<PosSecurityPolicy> {
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/pos/tenant-security', { signal }),
  );
  const cidrs = Array.isArray(res?.['allowed_cidrs'])
    ? res['allowed_cidrs'].filter((c): c is string => typeof c === 'string' && c.trim() !== '')
    : [];
  return {
    pairingMode: normalizePairingMode(res?.['pairing_mode']),
    deviceTtlDays: num(res?.['device_ttl_days']) || 30,
    allowedCidrs: cidrs,
    fingerprintRequired: Boolean(res?.['fingerprint_required']),
  };
}

export async function updatePosSecurityPolicy(
  policy: PosSecurityPolicy,
): Promise<PosSecurityPolicy> {
  const res = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/pos/tenant-security', {
      method: 'PUT',
      body: {
        pairing_mode: policy.pairingMode,
        device_ttl_days: policy.deviceTtlDays,
        allowed_cidrs: policy.allowedCidrs,
        fingerprint_required: policy.fingerprintRequired,
      },
    }),
  );
  const cidrs = Array.isArray(res?.['allowed_cidrs'])
    ? res['allowed_cidrs'].filter((c): c is string => typeof c === 'string' && c.trim() !== '')
    : [];
  return {
    pairingMode: normalizePairingMode(res?.['pairing_mode']),
    deviceTtlDays: num(res?.['device_ttl_days']) || policy.deviceTtlDays,
    allowedCidrs: cidrs,
    fingerprintRequired: Boolean(res?.['fingerprint_required']),
  };
}

/** Formats an 8-digit pairing code as `1234 5678` for readability. */
export function formatPairingCode(code: string): string {
  const digits = code.replace(/\s+/g, '');
  if (digits.length === 8) return `${digits.slice(0, 4)} ${digits.slice(4)}`;
  return code;
}
