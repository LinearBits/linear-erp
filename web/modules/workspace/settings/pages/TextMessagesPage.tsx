import { useState, type FormEvent } from 'react';
import { MessageSquareTextIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  FormCardFooter,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { errorText } from '../lib/common';
import { SettingRow, SettingRows, SETTINGS_COLUMN } from '../components/SettingRows';
import {
  COMPANY_TEXT_KEY,
  loadCompanyText,
  needsTest,
  needsToken,
  removeCompanyText,
  saveCompanyText,
  textDraft,
  textProblem,
  type CompanyText,
  type CompanyTextAccount,
  type CompanyTextDraft,
} from '../lib/companyText';

/** `/erp/settings/texts`: the Twilio account the company texts its customers through. */
export default function TextMessagesPage() {
  const texts = useErpResource(COMPANY_TEXT_KEY, loadCompanyText);
  return (
    <ErpPage
      size="small"
      icon={MessageSquareTextIcon}
      eyebrow="Settings"
      title="Text messages"
      description="Text customers about their bookings and online orders, through a Twilio account of your own."
    >
      {texts.data ? (
        <TextScreen
          key={`${texts.data.account?.checked_at ?? 'none'}:${texts.data.account?.per_day}:${texts.data.account?.order_texts}`}
          texts={texts.data}
        />
      ) : texts.error ? (
        <LoadFailed
          title="Could not load the text message settings."
          error={texts.error}
          onRetry={texts.reload}
        />
      ) : (
        <Skeleton ariaLabel="Loading the text message settings" className="h-64" />
      )}
    </ErpPage>
  );
}

function UsedNow({ account }: { readonly account: CompanyTextAccount | null }) {
  return (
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
            Texts leave from <strong className="text-ink">{account.sender}</strong> through your
            Twilio account. Tested <Timestamp value={account.checked_at} />. Sent today:{' '}
            {account.sent_today} of {account.per_day}.
            {account.stopped > 0 &&
              ` Numbers that asked you to stop, and get no texts: ${account.stopped}.`}
          </>
        ) : (
          'No text messages are sent: customers hear from you by email only. To text them, connect a Twilio account of your own below. Twilio delivers the texts and bills you for each one.'
        )}
      </p>
      {account?.problem && (
        <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
          {account.problem} Texts wait and are tried again for a while. Correct it below.
        </p>
      )}
    </ErpSection>
  );
}

function Replies({ account }: { readonly account: CompanyTextAccount }) {
  return (
    <ErpSection
      title="Let customers stop the texts"
      description="A customer who answers STOP must get no more texts. Twilio tells this system about the answer once you give it this address."
      className={SETTINGS_COLUMN}
    >
      <SettingRows>
        {!account.takes_replies ? (
          <p className={cn(chromeText.sm, 'm-0 px-3 py-2 text-ink2')}>
            You send under a name, and nobody can answer a name. Your texts do not say “Reply STOP”.
            To let customers stop them by answering, send from a Twilio phone number.
          </p>
        ) : account.reply_url ? (
          <SettingRow
            label="Address for answers"
            hint="In Twilio, open Phone Numbers, choose your number, and under Messaging paste this where it says “A message comes in”, as a Webhook with HTTP POST. With a Messaging Service, paste it under Integration, “Send a webhook”."
          >
            {(id) => (
              <TextInput
                id={id}
                readOnly
                value={account.reply_url}
                spellCheck={false}
                onFocus={(e) => e.target.select()}
              />
            )}
          </SettingRow>
        ) : (
          <p className={cn(chromeText.sm, 'm-0 px-3 py-2 text-ink2')}>
            This system does not know its own web address, so it cannot take answers yet. Ask who
            runs it.
          </p>
        )}
      </SettingRows>
    </ErpSection>
  );
}

function TextScreen({ texts }: { readonly texts: CompanyText }) {
  const toast = useToast();
  const { account } = texts;
  const [draft, setDraft] = useState<CompanyTextDraft>(() => textDraft(account));
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [wrong, setWrong] = useState<ReturnType<typeof textProblem>>(null);
  const kept = textDraft(account);
  const dirty = (Object.keys(kept) as (keyof CompanyTextDraft)[]).some((k) => kept[k] !== draft[k]);
  const { prompt } = useUnsavedChanges(dirty && !busy);
  const set = (patch: Partial<CompanyTextDraft>) => {
    setWrong(null);
    setDraft((d) => ({ ...d, ...patch }));
  };
  const errorOf = (field: keyof CompanyTextDraft) =>
    wrong?.field === field ? wrong.text : undefined;
  const tests = needsTest(draft, account) || draft.test_to.trim() !== '';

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
    const problem = textProblem(draft, account);
    setWrong(problem);
    if (!problem)
      void run(
        () => saveCompanyText(draft),
        tests ? 'The test text went out. Look for it on your phone.' : 'Saved',
      );
  };

  return (
    <ErpStack>
      <UsedNow account={account} />
      <ErpSection
        title="Your Twilio account"
        description="You find these in your Twilio console. Saving sends a test text to your own phone first; nothing changes if it does not go through."
        className={SETTINGS_COLUMN}
      >
        <form onSubmit={submit} noValidate>
          {error && <ErpFormError className="m-3">{error}</ErpFormError>}
          <SettingRows>
            <SettingRow label="Account SID" error={errorOf('account_sid')}>
              {(id) => (
                <TextInput
                  id={id}
                  value={draft.account_sid}
                  placeholder="AC…"
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => set({ account_sid: e.target.value })}
                />
              )}
            </SettingRow>
            <SettingRow
              label="Auth Token"
              error={errorOf('auth_token')}
              hint={
                account && !needsToken(draft, account)
                  ? 'Leave empty to keep the one you saved.'
                  : 'It is stored encrypted and never shown again.'
              }
            >
              {(id) => (
                <TextInput
                  id={id}
                  type="password"
                  value={draft.auth_token}
                  autoComplete="new-password"
                  onChange={(e) => set({ auth_token: e.target.value })}
                />
              )}
            </SettingRow>
            <SettingRow
              label="Send from"
              error={errorOf('sender')}
              hint="Your Twilio phone number with its country code. A Messaging Service SID (starts with MG) or a sender name of up to 11 letters and digits also works."
            >
              {(id) => (
                <TextInput
                  id={id}
                  value={draft.sender}
                  placeholder="+15550103000"
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => set({ sender: e.target.value })}
                />
              )}
            </SettingRow>
            <SettingRow
              label="Texts a day"
              error={errorOf('per_day')}
              hint="A limit you set for yourself, so a mistake cannot run up your Twilio bill. Texts over it wait for the next day."
            >
              {(id) => (
                <TextInput
                  placeholder="200"
                  id={id}
                  inputMode="numeric"
                  value={draft.per_day}
                  onChange={(e) => set({ per_day: e.target.value })}
                />
              )}
            </SettingRow>
            <SettingRow
              label="Your mobile number"
              error={errorOf('test_to')}
              hint={
                needsTest(draft, account)
                  ? 'The test text goes here. It is not stored.'
                  : 'Fill it in to send a test text again. It is not stored.'
              }
            >
              {(id) => (
                <TextInput
                  placeholder="+1 555 010 0142"
                  id={id}
                  type="tel"
                  value={draft.test_to}
                  autoComplete="off"
                  onChange={(e) => set({ test_to: e.target.value })}
                />
              )}
            </SettingRow>
            <ErpSwitch
              className="settings-row"
              label="Text guests about online orders"
              hint="A guest who ordered online gets a text when you accept the order, when it is ready and when you decline it, with a link to follow it."
              checked={draft.order_texts}
              onChange={(on) => set({ order_texts: on })}
            />
          </SettingRows>
          <FormCardFooter dirty={dirty}>
            <Btn type="submit" variant="primary" loading={busy}>
              {tests || !account ? 'Test and save' : 'Save'}
            </Btn>
            {account && (
              <Btn variant="quiet" disabled={busy} onClick={() => setRemoving(true)}>
                Stop texting
              </Btn>
            )}
          </FormCardFooter>
        </form>
      </ErpSection>
      {account && <Replies account={account} />}
      <ErpSection title="What is texted" className={SETTINGS_COLUMN} padded>
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          Appointments and table reservations: the confirmation, a change, a cancellation and the
          reminder. Switch each on in the bookings settings. Online orders: switch on above. A text
          goes only to the phone number the customer gave for that booking or order, and each one
          starts with your company’s name.
        </p>
        <ButtonLink
          to={erpModulePath('settings', 'configure/bookings')}
          size="xs"
          variant="quiet"
          className="w-fit"
        >
          Bookings settings
        </ButtonLink>
      </ErpSection>
      {prompt}
      <ConfirmDialog
        open={removing}
        title="Stop texting customers?"
        body="No text is sent until you connect an account again. Texts that are waiting are not sent. Customers with an email address still get email."
        confirmLabel="Stop texting"
        busy={busy}
        onConfirm={() => void run(removeCompanyText, 'Customers are no longer texted')}
        onClose={() => setRemoving(false)}
      />
    </ErpStack>
  );
}
