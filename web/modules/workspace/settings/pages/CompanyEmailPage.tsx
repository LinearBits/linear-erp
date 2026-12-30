import { useRef, useState, type FormEvent } from 'react';
import { EyeIcon, EyeOffIcon, MailIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  FormCardFooter,
  INPUT_CLS,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useErpResource, type ErpResourceHandle } from '@erp-platform/api/useErpResource';
import { useErpCompanyId } from '@erp/hooks/useErpSession';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { errorText } from '../lib/common';
import { SettingRow, SettingRows, SETTINGS_COLUMN } from '../components/SettingRows';
import {
  COMPANY_MAIL_KEY,
  MAIL_PORTS,
  loadCompanyMail,
  mailDraft,
  mailProblem,
  needsPassword,
  removeCompanyMail,
  saveCompanyMail,
  type CompanyMail,
  type CompanyMailDraft,
} from '../lib/companyMail';

const accountKey = (account: CompanyMail['account']) =>
  JSON.stringify([mailDraft(account), account?.checked_at]);

/** `/erp/settings/email`: the mail server the company sends through. */
export default function CompanyEmailPage() {
  const mail = useErpResource(COMPANY_MAIL_KEY, loadCompanyMail);
  const companyId = useErpCompanyId();
  return (
    <ErpPage
      size="small"
      icon={MailIcon}
      eyebrow="Settings"
      title="Company email"
      description="Where receipts, invoices, reminders and campaigns are sent from."
    >
      {mail.data ? (
        <MailScreen key={companyId} mail={mail.data} resource={mail} />
      ) : mail.error ? (
        <LoadFailed
          title="Could not load the email settings."
          error={mail.error}
          onRetry={mail.reload}
        />
      ) : (
        <Skeleton ariaLabel="Loading the email settings" className="h-64" />
      )}
    </ErpPage>
  );
}

function MailScreen({
  mail,
  resource,
}: {
  readonly mail: CompanyMail;
  readonly resource: ErpResourceHandle<CompanyMail>;
}) {
  const toast = useToast();
  const { account } = mail;
  const [draft, setDraft] = useState<CompanyMailDraft>(() => mailDraft(account));
  const [baseline, setBaseline] = useState(account);
  const [busy, setBusy] = useState(false);
  const writing = useRef(false);
  const [revealed, setRevealed] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [wrong, setWrong] = useState<ReturnType<typeof mailProblem>>(null);
  const kept = mailDraft(baseline);
  const dirty = (Object.keys(kept) as (keyof CompanyMailDraft)[]).some((k) => kept[k] !== draft[k]);
  const changed = accountKey(account) !== accountKey(baseline);
  const readError = resource.lastError || resource.error;
  const blocked = Boolean(resource.loading || readError || changed);
  const reset = (next: CompanyMail['account']) => {
    setBaseline(next);
    setDraft(mailDraft(next));
    setWrong(null);
    setError(null);
    setRevealed(false);
  };
  if (changed && !dirty && !busy) reset(account);
  const { prompt } = useUnsavedChanges(dirty && !busy);
  const set = (patch: Partial<CompanyMailDraft>) => {
    setWrong(null);
    setError(null);
    const next = { ...draft, ...patch };
    if (
      next.host.trim().toLowerCase() !== draft.host.trim().toLowerCase() ||
      next.port !== draft.port ||
      next.username.trim() !== draft.username.trim()
    ) {
      setRevealed(false);
      setDraft({ ...next, password: '' });
    } else {
      if (!next.password) setRevealed(false);
      setDraft(next);
    }
  };
  const errorOf = (field: keyof CompanyMailDraft) =>
    wrong?.field === field ? wrong.text : undefined;

  const run = async (work: () => Promise<CompanyMail>, done: string) => {
    if (busy || writing.current || blocked) return;
    writing.current = true;
    setRevealed(false);
    setBusy(true);
    setError(null);
    try {
      const next = await work();
      await resource.mutateOptimistic(next, async () => next, { revalidate: false });
      reset(next.account);
      toast.push(done, 'success');
    } catch (err) {
      setError(errorText(err, 'That did not work. Try again.'));
    } finally {
      writing.current = false;
      setBusy(false);
      setRemoving(false);
    }
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy || blocked) return;
    const problem = mailProblem(draft, account);
    setWrong(problem);
    if (problem) {
      const input = form.current?.elements.namedItem(problem.field);
      if (input instanceof HTMLElement) input.focus();
      return;
    }
    void run(() => saveCompanyMail(draft), 'The test mail went out. Look for it in your inbox.');
  };

  return (
    <ErpStack>
      <ErpSection
        title="What is used now"
        className={SETTINGS_COLUMN}
        padded
        actions={
          <>
            {account && (
              <Chip tone={account.problem ? 'bad' : 'good'} icon={null}>
                {account.problem ? 'Not working' : 'Working'}
              </Chip>
            )}
            <RefreshButton
              loading={resource.loading}
              disabled={busy || resource.loading}
              onClick={resource.reload}
            />
          </>
        }
      >
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {account ? (
            <>
              Mail leaves from <strong className="text-ink">{account.from_address}</strong> through{' '}
              {account.host}. Tested <Timestamp value={account.checked_at} />.
            </>
          ) : mail.shared_mail ? (
            'Mail leaves from the shared address of this system, in your company’s name. Answers go to the email address on your company profile. Campaigns need a mail server of your own.'
          ) : (
            'This system has no email set up, so nothing is sent. Ask who runs it.'
          )}
        </p>
        {account?.problem && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
            {account.problem} Mail waits and is tried again for a while. Correct it below.
          </p>
        )}
        {readError && (
          <LoadFailed
            bare
            quiet
            title="Could not refresh email settings"
            error={readError}
            onRetry={resource.reload}
          />
        )}
      </ErpSection>
      <ErpSection
        title="Your own mail server"
        description="Your mail provider lists these under SMTP. Saving sends a test mail to your own address first; nothing changes if it does not go through."
        className={SETTINGS_COLUMN}
      >
        <form ref={form} onSubmit={submit} noValidate>
          {error && <ErpFormError className="m-3">{error}</ErpFormError>}
          {changed && dirty && (
            <ErpFormError className="m-3">
              The saved settings changed. Discard your edits to load the current settings.
            </ErpFormError>
          )}
          <fieldset disabled={busy} className="m-0 min-w-0 border-0 p-0">
            <SettingRows>
              <SettingRow label="Mail server" error={errorOf('host')}>
                {(id) => (
                  <TextInput
                    id={id}
                    name="host"
                    aria-invalid={wrong?.field === 'host' || undefined}
                    value={draft.host}
                    placeholder="smtp.example.com"
                    autoComplete="off"
                    spellCheck={false}
                    onChange={(e) => set({ host: e.target.value })}
                  />
                )}
              </SettingRow>
              <SettingRow label="Port" error={errorOf('port')}>
                {(id) => (
                  <select
                    id={id}
                    name="port"
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={draft.port}
                    onChange={(e) => set({ port: e.target.value })}
                  >
                    {MAIL_PORTS.map((port) => (
                      <option key={port} value={port}>
                        {port === '587' ? '587, the usual one' : port}
                      </option>
                    ))}
                    {account && !MAIL_PORTS.some((port) => port === String(account.port)) && (
                      <option value={account.port}>{account.port}</option>
                    )}
                  </select>
                )}
              </SettingRow>
              <SettingRow label="User name" error={errorOf('username')}>
                {(id) => (
                  <TextInput
                    placeholder="orders@example.com"
                    id={id}
                    name="username"
                    aria-invalid={wrong?.field === 'username' || undefined}
                    value={draft.username}
                    autoComplete="off"
                    spellCheck={false}
                    onChange={(e) => set({ username: e.target.value })}
                  />
                )}
              </SettingRow>
              <SettingRow
                label="Password"
                error={errorOf('password')}
                hint={
                  account?.username && !needsPassword(draft, account)
                    ? 'Leave empty to keep the one you saved.'
                    : 'Some providers want an app password here.'
                }
              >
                {(id) => (
                  <div className="flex items-center gap-2">
                    <TextInput
                      id={id}
                      name="password"
                      aria-invalid={wrong?.field === 'password' || undefined}
                      type={revealed ? 'text' : 'password'}
                      value={draft.password}
                      autoComplete="new-password"
                      spellCheck={false}
                      onChange={(e) => set({ password: e.target.value })}
                    />
                    <Btn
                      type="button"
                      variant="quiet"
                      size="sm"
                      disabled={!draft.password}
                      aria-label={revealed ? 'Hide password' : 'Show password'}
                      icon={revealed ? <EyeOffIcon /> : <EyeIcon />}
                      onClick={() => setRevealed(!revealed)}
                    />
                  </div>
                )}
              </SettingRow>
              <SettingRow
                label="Send from"
                error={errorOf('from_address')}
                hint="The address your customers see. The mail server must allow it."
              >
                {(id) => (
                  <TextInput
                    id={id}
                    name="from_address"
                    aria-invalid={wrong?.field === 'from_address' || undefined}
                    type="email"
                    value={draft.from_address}
                    placeholder="hello@example.com"
                    autoComplete="off"
                    onChange={(e) => set({ from_address: e.target.value })}
                  />
                )}
              </SettingRow>
              <SettingRow
                label="Campaign mails a day"
                error={errorOf('campaign_per_day')}
                hint="Providers stop accounts that send more than they allow. The rest of a campaign goes out the next day. Receipts and invoices do not count."
              >
                {(id) => (
                  <TextInput
                    placeholder="500"
                    id={id}
                    name="campaign_per_day"
                    aria-invalid={wrong?.field === 'campaign_per_day' || undefined}
                    inputMode="numeric"
                    value={draft.campaign_per_day}
                    onChange={(e) => set({ campaign_per_day: e.target.value })}
                  />
                )}
              </SettingRow>
            </SettingRows>
          </fieldset>
          <FormCardFooter dirty={dirty}>
            <Btn type="submit" variant="primary" loading={busy} disabled={blocked}>
              {dirty || !account ? 'Test and save' : 'Test again'}
            </Btn>
            {dirty && (
              <Btn variant="quiet" type="button" disabled={busy} onClick={() => reset(account)}>
                Discard changes
              </Btn>
            )}
            {account && (
              <Btn variant="quiet" disabled={busy || blocked} onClick={() => setRemoving(true)}>
                Stop using it
              </Btn>
            )}
          </FormCardFooter>
        </form>
      </ErpSection>
      {prompt}
      <ConfirmDialog
        open={removing}
        title="Stop using your own mail server?"
        body={
          mail.shared_mail
            ? 'Mail leaves from the shared address again. Campaigns that are going out wait until you set up a server.'
            : 'No mail is sent until you set up a server again.'
        }
        confirmLabel="Stop using it"
        busy={busy}
        onConfirm={() =>
          void run(
            removeCompanyMail,
            mail.shared_mail
              ? 'Mail leaves from the shared address again'
              : 'The mail server was removed. No email is configured.',
          )
        }
        onClose={() => setRemoving(false)}
      />
    </ErpStack>
  );
}
