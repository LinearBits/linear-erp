import { SERVER_ERROR_MESSAGE } from '@linearbits/shared/api/request';

export interface RequestFailure {
  status?: number | undefined;
  error?: string | null | undefined;
}

export type RequestErrorKind = 'network' | 'rate-limited' | 'server' | 'client';

export const REQUEST_ERROR_COPY = {
  network: "We couldn't reach the server. Check your connection and try again.",
  'rate-limited': 'Too many attempts. Wait a minute and try again.',
  server: SERVER_ERROR_MESSAGE,
} as const;

const NETWORK_PATTERN =
  /network error|failed to fetch|load failed|networkerror|request aborted|timed out|timeout|deadline exceeded|response was empty/i;
const RATE_LIMIT_PATTERN = /rate limit|too many (?:requests|attempts)/i;
const SERVER_PATTERN =
  /^(?:platform )?request failed \(\d+\)|database unavailable|server busy|activation failed|lookup failed|internal server error|service unavailable|bad gateway|gateway timeout|upstream|went wrong on our side/i;
const STATUS_IN_MESSAGE = /request failed \((\d{3})\)/i;

function statusOf({ status, error }: RequestFailure): number | undefined {
  if (typeof status === 'number' && status > 0) return status;
  const match = error ? STATUS_IN_MESSAGE.exec(error) : null;
  return match ? Number(match[1]) : status;
}

export function classifyRequestError(failure: RequestFailure): RequestErrorKind {
  const status = statusOf(failure);
  const message = failure.error ?? '';
  if (status === 0 || (status === undefined && NETWORK_PATTERN.test(message))) return 'network';
  if (status === 429 || RATE_LIMIT_PATTERN.test(message)) return 'rate-limited';
  if ((status !== undefined && status >= 500) || SERVER_PATTERN.test(message)) return 'server';
  return 'client';
}

export function humanizeRequestError(failure: RequestFailure, fallback?: string): string {
  const kind = classifyRequestError(failure);
  if (kind !== 'client') return REQUEST_ERROR_COPY[kind];
  const message = failure.error?.trim();
  return message || fallback || REQUEST_ERROR_COPY.server;
}

export function requestErrorSentence(failure: RequestFailure, fallback: string): string {
  const text = humanizeRequestError(failure, fallback).trim();
  const sentence = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(sentence) ? sentence : `${sentence}.`;
}

export function humanizeThrownError(err: unknown, fallback: string): string {
  const message = err instanceof Error ? err.message : typeof err === 'string' ? err : '';
  const kind = classifyRequestError({ error: message });
  return kind === 'client' ? fallback : REQUEST_ERROR_COPY[kind];
}
