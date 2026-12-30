import { callErpFunction } from '@erp-platform/api/client';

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
export const MAIL_PORTS = ['587', '465', '2525'] as const;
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
    account.host.toLowerCase() !== draft.host.trim().toLowerCase() ||
    String(account.port) !== draft.port ||
    account.username !== draft.username.trim());

export function mailProblem(
  draft: CompanyMailDraft,
  account: CompanyMailAccount | null,
): { readonly field: keyof CompanyMailDraft; readonly text: string } | null {
  if (!draft.host.trim()) return { field: 'host', text: 'Enter the name of the mail server.' };
  const host = draft.host.trim();
  if (
    host.length > 254 ||
    !host.split('.').every((part) => /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/i.test(part))
  )
    return { field: 'host', text: 'Enter the server name alone, without a URL or port.' };
  if (!MAIL_PORTS.some((port) => port === draft.port) && draft.port !== String(account?.port))
    return { field: 'port', text: 'Choose port 465, 587 or 2525.' };
  if (draft.username.trim().length > 254 || /[\r\n]/.test(draft.username.trim()))
    return { field: 'username', text: 'Check the user name your mail provider gave you.' };
  if (draft.password && !draft.username.trim())
    return { field: 'username', text: 'Enter the user name for this password.' };
  if (new TextEncoder().encode(draft.password).length > 512)
    return { field: 'password', text: 'The password is too long.' };
  if (needsPassword(draft, account) && !draft.password)
    return { field: 'password', text: 'Enter the password for this server.' };
  const address = draft.from_address.trim();
  if (
    address.length > 254 ||
    !/^[^@\s<>,;]+@[^@\s<>,;]+$/.test(address) ||
    /(^\.|\.\.|\.@|@\.|\.$)/.test(address)
  )
    return { field: 'from_address', text: 'Enter the address your customers will see.' };
  const perDay = Number(draft.campaign_per_day);
  if (
    !/^\d+$/.test(draft.campaign_per_day.trim()) ||
    !Number.isInteger(perDay) ||
    perDay < 1 ||
    perDay > 100_000
  )
    return { field: 'campaign_per_day', text: 'Enter a number from 1 to 100,000.' };
  return null;
}

export const loadCompanyMail = (signal?: AbortSignal) =>
  callErpFunction<CompanyMail>('getCompanyMail', {}, signal);

export const saveCompanyMail = (draft: CompanyMailDraft) =>
  callErpFunction<CompanyMail>('saveCompanyMail', {
    host: draft.host.trim().toLowerCase(),
    port: Number(draft.port),
    username: draft.username.trim(),
    password: draft.password,
    from_address: draft.from_address.trim(),
    campaign_per_day: Number(draft.campaign_per_day),
  });

export const removeCompanyMail = () => callErpFunction<CompanyMail>('removeCompanyMail', {});
