import { useState, type FormEvent } from 'react';
import { MailIcon } from 'lucide-react';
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
import { useErpResource } from '@erp-platform/api/useErpResource';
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
  loadCompanyMail,
  mailDraft,
  mailProblem,
  needsPassword,
  removeCompanyMail,
  saveCompanyMail,
  type CompanyMail,
  type CompanyMailDraft,
} from '../lib/companyMail';

const PORTS = [
  { value: '587', label: '587, the usual one' },
  { value: '465', label: '465' },
  { value: '2525', label: '2525' },
];

/** `/erp/settings/email`: the mail server the company sends through. */
export default function CompanyEmailPage() {
  const mail = useErpResource(COMPANY_MAIL_KEY, loadCompanyMail);
  return (
    <ErpPage
      size="small"
      icon={MailIcon}
      eyebrow="Settings"
      title="Company email"
      description="Where receipts, invoices, reminders and campaigns are sent from."
    >
      {mail.data ? (
        <MailScreen key={mail.data.account?.checked_at ?? 'none'} mail={mail.data} />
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

function MailScreen({ mail }: { readonly mail: CompanyMail }) {
  const toast = useToast();
  const { account } = mail;
  const [draft, setDraft] = useState<CompanyMailDraft>(() => mailDraft(account));
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [wrong, setWrong] = useState<ReturnType<typeof mailProblem>>(null);
  const kept = mailDraft(account);
  const dirty = (Object.keys(kept) as (keyof CompanyMailDraft)[]).some((k) => kept[k] !== draft[k]);
  const { prompt } = useUnsavedChanges(dirty && !busy);
  const set = (patch: Partial<CompanyMailDraft>) => {
    setWrong(null);
    setDraft((d) => ({ ...d, ...patch }));
  };
  const errorOf = (field: keyof CompanyMailDraft) =>
    wrong?.field === field ? wrong.text : undefined;

  const run = async (work: () => Promise<unknown>, done: string) => {
    setBusy(true);
    setError(null);
    try {
      await work();
      toast.push(done, 'success');
    } catch (err) {
      setError(errorText(err, 'That did not work. Try again.'));
    } finally {
      setBusy(false);
      setRemoving(false);
    }
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const problem = mailProblem(draft, account);
    setWrong(problem);
    if (!problem)
      void run(() => saveCompanyMail(draft), 'The test mail went out. Look for it in your inbox.');
  };

  return (
    <ErpStack>
      <ErpSection
        title="What is used now"
        className={SETTINGS_COLUMN}
        padded
        actions={
          account && (
            <Chip tone={account.problem ? 'bad' : 'good'} icon={null}>
              {account.problem ? 'Not working' : 'Working'}
            </Chip>
          )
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
      </ErpSection>
      <ErpSection
        title="Your own mail server"
        description="Your mail provider lists these under SMTP. Saving sends a test mail to your own address first; nothing changes if it does not go through."
        className={SETTINGS_COLUMN}
      >
        <form onSubmit={submit} noValidate>
          {error && <ErpFormError className="m-3">{error}</ErpFormError>}
          <SettingRows>
            <SettingRow label="Mail server" error={errorOf('host')}>
              {(id) => (
                <TextInput
                  id={id}
                  value={draft.host}
                  placeholder="smtp.example.com"
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => set({ host: e.target.value })}
                />
              )}
            </SettingRow>
            <SettingRow label="Port">
              {(id) => (
                <select
                  id={id}
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={draft.port}
                  onChange={(e) => set({ port: e.target.value })}
                >
                  {PORTS.map((p) => (
                    <option key={p.value} value={p.value}>
                      {p.label}
                    </option>
                  ))}
                </select>
              )}
            </SettingRow>
            <SettingRow label="User name">
              {(id) => (
                <TextInput
                  placeholder="orders@example.com"
                  id={id}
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
                <TextInput
                  id={id}
                  type="password"
                  value={draft.password}
                  autoComplete="new-password"
                  onChange={(e) => set({ password: e.target.value })}
                />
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
                  inputMode="numeric"
                  value={draft.campaign_per_day}
                  onChange={(e) => set({ campaign_per_day: e.target.value })}
                />
              )}
            </SettingRow>
          </SettingRows>
          <FormCardFooter dirty={dirty}>
            <Btn type="submit" variant="primary" loading={busy}>
              {dirty || !account ? 'Test and save' : 'Test again'}
            </Btn>
            {account && (
              <Btn variant="quiet" disabled={busy} onClick={() => setRemoving(true)}>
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
        onConfirm={() => void run(removeCompanyMail, 'Mail leaves from the shared address again')}
        onClose={() => setRemoving(false)}
      />
    </ErpStack>
  );
}
