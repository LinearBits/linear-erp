import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** The mail server a company sends through (`getCompanyMail`). */
export interface CompanyMailAccount {
  readonly host: string;
  readonly port: number;
  readonly username: string;
  readonly from_address: string;
  readonly campaign_per_day: number;
  readonly checked_at: string;
  readonly problem: string;
  readonly problem_at?: string;
}

export interface CompanyMail {
  readonly account: CompanyMailAccount | null;
  /** This installation can send mail from its shared address. */
  readonly shared_mail: boolean;
}

export interface CompanyMailDraft {
  readonly host: string;
  readonly port: string;
  readonly username: string;
  readonly password: string;
  readonly from_address: string;
  readonly campaign_per_day: string;
}

export const COMPANY_MAIL_KEY = 'settings:company-mail';
const DEFAULT_PER_DAY = 400;

export const mailDraft = (account: CompanyMailAccount | null): CompanyMailDraft => ({
  host: account?.host ?? '',
  port: String(account?.port ?? 587),
  username: account?.username ?? '',
  password: '',
  from_address: account?.from_address ?? '',
  campaign_per_day: String(account?.campaign_per_day ?? DEFAULT_PER_DAY),
});

/** The stored password stays only while it goes to the same server and user. */
export const needsPassword = (draft: CompanyMailDraft, account: CompanyMailAccount | null) =>
  draft.username.trim() !== '' &&
  (!account?.username ||
    account.host !== draft.host.trim().toLowerCase() ||
    String(account.port) !== draft.port ||
    account.username !== draft.username.trim());

export function mailProblem(
  draft: CompanyMailDraft,
  account: CompanyMailAccount | null,
): { readonly field: keyof CompanyMailDraft; readonly text: string } | null {
  if (!draft.host.trim()) return { field: 'host', text: 'Enter the name of the mail server.' };
  if (needsPassword(draft, account) && !draft.password)
    return { field: 'password', text: 'Enter the password for this server.' };
  if (!/^[^@\s]+@[^@\s]+$/.test(draft.from_address.trim()))
    return { field: 'from_address', text: 'Enter the address your customers will see.' };
  const perDay = Number(draft.campaign_per_day);
  if (!Number.isInteger(perDay) || perDay < 1 || perDay > 100_000)
    return { field: 'campaign_per_day', text: 'Enter a number from 1 to 100,000.' };
  return null;
}

export const loadCompanyMail = (signal?: AbortSignal) =>
  callErpFunction<CompanyMail>('getCompanyMail', {}, signal);

async function changed(name: string, payload: Record<string, unknown>): Promise<CompanyMail> {
  const next = await callErpFunction<CompanyMail>(name, payload);
  invalidateErpResources(COMPANY_MAIL_KEY);
  return next;
}

export const saveCompanyMail = (draft: CompanyMailDraft) =>
  changed('saveCompanyMail', {
    host: draft.host.trim(),
    port: Number(draft.port),
    username: draft.username.trim(),
    password: draft.password,
    from_address: draft.from_address.trim(),
    campaign_per_day: Number(draft.campaign_per_day),
  });

export const removeCompanyMail = () => changed('removeCompanyMail', {});
