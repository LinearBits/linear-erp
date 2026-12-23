import { callErpFunction } from '@erp-platform/api/client';

/** How people must have signed in to LinearBits to open the workspace (`getWorkspaceSignInRules`). */
export interface SignInRules {
  /** Accepted ways of signing in; empty accepts every way. */
  readonly methods: readonly string[];
  /** How long a sign-in counts; 0 is as long as LinearBits keeps it. */
  readonly maxHours: number;
  /** How long LinearBits keeps a sign-in. */
  readonly longestHours: number;
  /** The ways LinearBits offers now. */
  readonly offered: readonly string[];
  /** None of the accepted ways is offered any more, so every way is let in. */
  readonly paused: boolean;
  /** How and when the person reading this signed in; empty when it is not known. */
  readonly yourMethod: string;
  readonly yourSignedInAt: string;
}

const METHOD_LABELS: Readonly<Record<string, string>> = {
  password: 'Email and password',
  google: 'Google',
  github: 'GitHub',
  phone: 'Code sent to a phone',
  wallet: 'Crypto wallet',
};

export const methodLabel = (method: string): string => METHOD_LABELS[method] ?? method;

function strings(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : [];
}

function hours(value: unknown): number {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : 0;
}

function readRules(row: Readonly<Record<string, unknown>> | null): SignInRules {
  if (row?.['applies'] !== true) {
    throw new Error('The server did not say how people may sign in.');
  }
  const at = row['your_signed_in_at'];
  return {
    methods: strings(row['allowed_methods']),
    maxHours: hours(row['max_session_hours']),
    longestHours: hours(row['session_limit_hours']),
    offered: strings(row['offered_methods']),
    paused: row['methods_paused'] === true,
    yourMethod: typeof row['your_method'] === 'string' ? row['your_method'] : '',
    yourSignedInAt: typeof at === 'string' ? at : '',
  };
}

export async function getSignInRules(signal: AbortSignal): Promise<SignInRules> {
  return readRules(
    await callErpFunction<Record<string, unknown> | null>('getWorkspaceSignInRules', {}, signal),
  );
}

export async function saveSignInRules(
  methods: readonly string[],
  maxHours: number,
): Promise<SignInRules> {
  return readRules(
    await callErpFunction<Record<string, unknown> | null>('updateWorkspaceSignInRules', {
      allowed_methods: methods,
      max_session_hours: maxHours,
    }),
  );
}

/** "12 hours", or "7 days" for whole days. */
export function sessionLabel(limit: number): string {
  if (limit % 24 === 0) return limit === 24 ? '1 day' : `${limit / 24} days`;
  return limit === 1 ? '1 hour' : `${limit} hours`;
}

const SESSION_CHOICES = [8, 12, 24, 72, 168] as const;

/** No limit of its own first, then the usual ones, with the workspace's own among them. */
export function sessionChoices(
  rules: SignInRules,
): readonly { readonly value: number; readonly label: string }[] {
  const values = new Set<number>(SESSION_CHOICES);
  if (rules.maxHours) values.add(rules.maxHours);
  return [
    { value: 0, label: `As long as LinearBits keeps it (${sessionLabel(rules.longestHours)})` },
    ...[...values]
      .sort((a, b) => a - b)
      .map((value) => ({ value, label: `Every ${sessionLabel(value).replace(/^1 /, '')}` })),
  ];
}

/** The person's own sign-in is already older than `limit`: saving it signs them out of the workspace. */
export function ownSignInTooOld(rules: SignInRules, limit: number, now = Date.now()): boolean {
  if (!limit) return false;
  const at = Date.parse(rules.yourSignedInAt);
  return Number.isNaN(at) || now - at >= limit * 3_600_000;
}
