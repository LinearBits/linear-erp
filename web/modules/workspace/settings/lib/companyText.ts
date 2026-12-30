import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** The Twilio account a company texts its customers through (`getCompanyText`). */
export interface CompanyTextAccount {
  readonly account_sid: string;
  readonly sender: string;
  readonly per_day: number;
  readonly order_texts: boolean;
  /** Where Twilio is to post what customers answer; empty when the server does not know its address. */
  readonly reply_url: string;
  /** False for a sender name, which nobody can answer. */
  readonly takes_replies: boolean;
  readonly checked_at: string;
  readonly problem: string;
  readonly problem_at?: string;
  readonly sent_today: number;
  readonly stopped: number;
}

export interface CompanyText {
  readonly account: CompanyTextAccount | null;
}

export interface CompanyTextDraft {
  readonly account_sid: string;
  readonly auth_token: string;
  readonly sender: string;
  readonly per_day: string;
  readonly order_texts: boolean;
  readonly test_to: string;
}

export const COMPANY_TEXT_KEY = 'settings:company-text';
const DEFAULT_PER_DAY = 200;
const MAX_PER_DAY = 10_000;

export const textDraft = (account: CompanyTextAccount | null): CompanyTextDraft => ({
  account_sid: account?.account_sid ?? '',
  auth_token: '',
  sender: account?.sender ?? '',
  per_day: String(account?.per_day ?? DEFAULT_PER_DAY),
  order_texts: account?.order_texts ?? false,
  test_to: '',
});

const senderNumber = /^\+[1-9]\d{7,14}$/;

function normalizedSender(sender: string) {
  const trimmed = sender.trim();
  const number = trimmed.replace(/[ ()-]/g, '');
  return senderNumber.test(number) ? number : trimmed;
}

const validSender = (sender: string) =>
  senderNumber.test(sender) ||
  /^MG[0-9a-fA-F]{32}$/.test(sender) ||
  (/^[A-Za-z0-9 ]{2,11}$/.test(sender) && /[A-Za-z]/.test(sender));

/** The stored token stays only while it goes to the same Twilio account. */
export const needsToken = (draft: CompanyTextDraft, account: CompanyTextAccount | null) =>
  !account || account.account_sid !== draft.account_sid.trim();

/** A new account, token or sender is saved only after a test text went out. */
export const needsTest = (draft: CompanyTextDraft, account: CompanyTextAccount | null) =>
  needsToken(draft, account) ||
  draft.auth_token.trim() !== '' ||
  (account !== null && normalizedSender(account.sender) !== normalizedSender(draft.sender));

export function textProblem(
  draft: CompanyTextDraft,
  account: CompanyTextAccount | null,
): { readonly field: keyof CompanyTextDraft; readonly text: string } | null {
  if (!/^AC[0-9a-fA-F]{32}$/.test(draft.account_sid.trim()))
    return {
      field: 'account_sid',
      text: 'Enter the Account SID from Twilio. It starts with AC and has 34 characters.',
    };
  if (needsToken(draft, account) && !draft.auth_token.trim())
    return { field: 'auth_token', text: 'Enter the Auth Token of this account.' };
  const token = draft.auth_token.trim();
  if (token && (token.length < 16 || token.length > 128 || /[ \t\r\n]/.test(token)))
    return { field: 'auth_token', text: 'Enter the Auth Token from your Twilio console.' };
  if (!validSender(normalizedSender(draft.sender)))
    return {
      field: 'sender',
      text: 'Enter your Twilio number with its country code, a Messaging Service SID or a sender name.',
    };
  const perDay = Number(draft.per_day);
  if (!/^\d+$/.test(draft.per_day.trim()) || perDay < 1 || perDay > MAX_PER_DAY)
    return { field: 'per_day', text: 'Enter a number from 1 to 10,000.' };
  if (needsTest(draft, account) && !draft.test_to.trim())
    return { field: 'test_to', text: 'Enter your own mobile number for the test text.' };
  if (/[^0-9+().\s-]/.test(draft.test_to) || (draft.test_to.trim() && !/\d/.test(draft.test_to)))
    return { field: 'test_to', text: 'Enter a mobile number with its country code.' };
  return null;
}

export const loadCompanyText = (signal?: AbortSignal) =>
  callErpFunction<CompanyText>('getCompanyText', {}, signal);

async function changed(name: string, payload: Record<string, unknown>): Promise<CompanyText> {
  const next = await callErpFunction<CompanyText>(name, payload);
  invalidateErpResources(COMPANY_TEXT_KEY);
  return next;
}

export const saveCompanyText = (draft: CompanyTextDraft) =>
  changed('saveCompanyText', {
    account_sid: draft.account_sid.trim(),
    auth_token: draft.auth_token.trim(),
    sender: draft.sender.trim(),
    per_day: Number(draft.per_day),
    order_texts: draft.order_texts,
    test_to: draft.test_to.trim(),
  });

export const removeCompanyText = () => changed('removeCompanyText', {});
