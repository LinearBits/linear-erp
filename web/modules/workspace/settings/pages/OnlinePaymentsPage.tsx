import { useEffect, useRef, useState, type FormEvent } from 'react';
import { CreditCardIcon } from 'lucide-react';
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
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { OnlinePaymentsToCheck, OnlineRefundJobs } from '@erp/components/OnlinePaymentList';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/common';
import { SettingRow, SettingRows, SETTINGS_COLUMN } from '../components/SettingRows';
import {
  DEFAULT_PROVIDERS,
  keyMode,
  keyModeUnknown,
  keyProblem,
  loadOnlinePayments,
  ONLINE_PAYMENTS_KEY,
  providerCopy,
  removeOnlinePayments,
  saveOnlinePayments,
  signingSecretProblem,
  type OnlinePaymentAccount,
  type OnlinePaymentProviderInfo,
} from '../lib/onlinePayments';

/** `/erp/settings/online-payments`: the company's own payment provider account. */
export default function OnlinePaymentsPage() {
  const read = useReviewResource(ONLINE_PAYMENTS_KEY, loadOnlinePayments);
  const stale = read.lastError ?? read.error;
  return (
    <ErpPage
      size="small"
      icon={CreditCardIcon}
      eyebrow="Settings"
      title="Online payments"
      description="Let customers pay an invoice from the link you send them, and guests pay an online order on its page. The money goes straight to your own payment account."
    >
      {stale && (
        <LoadFailed
          title="Could not load the online payment settings."
          error={stale}
          onRetry={read.reload}
        />
      )}
      {read.data ? (
        <PaymentsScreen
          locked={read.loading || Boolean(stale)}
          account={read.data.account}
          providers={read.data.providers?.length ? read.data.providers : DEFAULT_PROVIDERS}
        />
      ) : !stale ? (
        <Skeleton ariaLabel="Loading the online payment settings" className="h-64" />
      ) : null}
    </ErpPage>
  );
}

function nowTaken(account: OnlinePaymentAccount): string {
  if (account.pay_invoices && account.pay_orders)
    return 'Customers can pay invoices and online orders online.';
  if (account.pay_invoices) return 'Customers can pay invoices online.';
  if (account.pay_orders) return 'Guests can pay online orders on the page.';
  return 'Customers cannot pay online yet.';
}

function PaymentsScreen({
  locked,
  account,
  providers,
}: {
  readonly account: OnlinePaymentAccount | null;
  readonly locked: boolean;
  readonly providers: readonly OnlinePaymentProviderInfo[];
}) {
  const toast = useToast();
  const can = useErpCan();
  const activeProvider = account?.provider || providers[0]?.name || 'stripe';
  const [selectedProvider, setSelectedProvider] = useState(activeProvider);
  const [key, setKey] = useState('');
  const [mode, setMode] = useState<'' | 'sandbox' | 'live'>('');
  const [secret, setSecret] = useState('');
  const [wrong, setWrong] = useState<{ field: 'key' | 'mode' | 'secret'; text: string } | null>(
    null,
  );
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const busy = saving || locked;
  const [confirmChange, setConfirmChange] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [secretRemoved, setSecretRemoved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { prompt } = useUnsavedChanges((key !== '' || secret !== '') && !saving);

  useEffect(() => {
    setSelectedProvider(activeProvider);
    setKey('');
    setMode('');
    setSecret('');
    setConfirmChange(false);
  }, [activeProvider]);

  const connectedName = account?.provider_title || 'Stripe';
  const selectedInfo = providers.find((p) => p.name === selectedProvider);
  const selectedCopy = providerCopy(selectedProvider, selectedInfo?.title);
  const connectedCopy = providerCopy(account?.provider || 'stripe', connectedName);
  const askMode = keyModeUnknown(key, selectedProvider);
  const detectedMode = keyMode(key, selectedProvider);
  const targetMode = askMode ? mode : detectedMode;
  const switching = Boolean(account && selectedProvider !== account.provider);
  const changesMode = Boolean(account && targetMode && account.live !== (targetMode === 'live'));

  const run = async (work: () => Promise<unknown>, done: string, clear?: () => void) => {
    if (busy || inFlight.current) return;
    inFlight.current = true;
    setSaving(true);
    setError(null);
    try {
      await work();
      clear?.();
      toast.push(done, 'success');
    } catch (err) {
      setError(errorText(err, 'That did not work. Try again.'));
    } finally {
      inFlight.current = false;
      setSaving(false);
      setConfirmChange(false);
      setRemoving(false);
    }
  };
  const saveKey = (event?: FormEvent) => {
    event?.preventDefault();
    if (busy) return;
    const problem = keyProblem(key, selectedProvider);
    setWrong(problem ? { field: 'key', text: problem } : null);
    if (!problem && askMode && !mode) {
      setWrong({ field: 'mode', text: 'Choose sandbox or live.' });
      return;
    }
    if (!problem) {
      if ((switching || changesMode) && !confirmChange) {
        setConfirmChange(true);
        return;
      }
      const includeProvider = selectedProvider !== (account?.provider ?? 'stripe');
      void run(
        async () => {
          const next = await saveOnlinePayments({
            ...(includeProvider ? { provider: selectedProvider } : {}),
            secret_key: key,
            ...(askMode ? { live: mode === 'live' } : {}),
          });
          if (account?.webhook_secret_set) setSecretRemoved(!next.account?.webhook_secret_set);
        },
        `${selectedCopy.title} accepted the key`,
        () => {
          setKey('');
          setMode('');
          // The secret was typed for the provider that was just replaced.
          if (switching || changesMode) setSecret('');
        },
      );
    }
  };
  const saveSecret = (event: FormEvent) => {
    event.preventDefault();
    const problem = signingSecretProblem(secret, account?.provider || 'stripe');
    setWrong(problem ? { field: 'secret', text: problem } : null);
    if (!problem)
      void run(
        () => saveOnlinePayments({ webhook_secret: secret }),
        'Signing secret saved',
        () => setSecret(''),
      );
  };

  return (
    <ErpStack>
      {error && <ErpFormError className={SETTINGS_COLUMN}>{error}</ErpFormError>}
      <ErpSection
        title="What is used now"
        className={SETTINGS_COLUMN}
        padded
        actions={
          account && (
            <Chip tone={account.live ? 'good' : 'warn'} icon={null}>
              {account.live ? 'Live' : 'Test mode'}
            </Chip>
          )
        }
      >
        {account ? (
          <>
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              Connected to {connectedName} with the key that ends in{' '}
              <strong className="text-ink">{account.key_hint}</strong>.
              {account.checked_at && (
                <>
                  {' '}
                  Checked <Timestamp value={account.checked_at} />.
                </>
              )}{' '}
              {nowTaken(account)}
            </p>
            {!account.live && (
              <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
                This is a test key: no real money moves. Try a payment with one of {connectedName}’s
                test cards, then paste your live key.
              </p>
            )}
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {account.webhook_seen_at ? (
                <>
                  Last message from {connectedName}: <Timestamp value={account.webhook_seen_at} />.
                </>
              ) : (
                `No message from ${connectedName} has arrived yet.`
              )}
            </p>
          </>
        ) : (
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
            Customers cannot pay online yet. Connect your own Stripe or Revolut account in three
            steps. Each payment goes straight to that account; this system never holds your money
            and never sees a card number.
          </p>
        )}
      </ErpSection>

      <ErpSection
        title={`Step 1: Your ${selectedCopy.title} key`}
        description={selectedCopy.keySectionDescription}
        className={SETTINGS_COLUMN}
      >
        <form onSubmit={saveKey} noValidate>
          <SettingRows>
            {providers.length > 1 && (
              <SettingRow
                label="Payment provider"
                hint={
                  switching
                    ? `Switching from ${connectedName} to ${selectedCopy.title} closes open payment pages first and clears the old webhook secret.`
                    : 'Choose which provider holds your merchant account.'
                }
              >
                {(id) => (
                  <select
                    id={id}
                    className={cn(INPUT_CLS, 'w-full')}
                    value={selectedProvider}
                    disabled={busy}
                    onChange={(e) => {
                      setSelectedProvider(e.target.value);
                      setKey('');
                      setMode('');
                      setWrong(null);
                    }}
                  >
                    {providers.map((p) => (
                      <option key={p.name} value={p.name}>
                        {p.title}
                      </option>
                    ))}
                  </select>
                )}
              </SettingRow>
            )}
            <SettingRow
              label="Secret key"
              error={wrong?.field === 'key' ? wrong.text : undefined}
              hint={
                account && !switching
                  ? `Leave empty to keep the key that ends in ${account.key_hint}.`
                  : selectedCopy.keyHint
              }
            >
              {(id) => (
                <TextInput
                  id={id}
                  type="password"
                  disabled={busy}
                  value={key}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => {
                    setWrong(null);
                    setKey(e.target.value);
                    setMode('');
                  }}
                />
              )}
            </SettingRow>
            {detectedMode && (
              <SettingRow label="Account of this key">
                <Chip tone={detectedMode === 'live' ? 'good' : 'warn'}>
                  {detectedMode === 'live' ? 'Live, for real payments' : 'Test mode'}
                </Chip>
              </SettingRow>
            )}
            {askMode && (
              <SettingRow
                label="Account of this key"
                error={wrong?.field === 'mode' ? wrong.text : undefined}
                hint={`The key does not say which ${selectedCopy.title} account it is from.`}
              >
                {(id) => (
                  <select
                    id={id}
                    className={cn(INPUT_CLS, 'w-full')}
                    value={mode}
                    disabled={busy}
                    onChange={(e) => {
                      setWrong(null);
                      setMode(e.target.value as typeof mode);
                    }}
                  >
                    <option value="">Choose one</option>
                    <option value="sandbox">Sandbox, for tests</option>
                    <option value="live">Live, for real payments</option>
                  </select>
                )}
              </SettingRow>
            )}
          </SettingRows>
          <FormCardFooter dirty={key !== ''}>
            <Btn type="submit" variant="primary" loading={saving} disabled={busy}>
              {switching
                ? `Switch to ${selectedCopy.title}`
                : account
                  ? 'Check and replace the key'
                  : 'Check and connect'}
            </Btn>
            {account && (
              <Btn variant="quiet" disabled={busy} onClick={() => setRemoving(true)}>
                Disconnect
              </Btn>
            )}
          </FormCardFooter>
        </form>
      </ErpSection>

      {account && (
        <ErpSection
          title={`Step 2: Let ${connectedName} tell you about payments`}
          description={connectedCopy.webhookSectionDescription(connectedName)}
          className={SETTINGS_COLUMN}
        >
          <form onSubmit={saveSecret} noValidate>
            {secretRemoved && !account.webhook_secret_set && (
              <p
                role="status"
                aria-label="Signing secret needed"
                className={cn(chromeText.sm, 'm-0 px-4 pt-3 text-warn')}
              >
                The old signing secret was removed, because the new key may be of another{' '}
                {connectedName} account. Customers cannot pay online now. Paste the signing secret
                of that account here, then switch payments on again in step 3.
              </p>
            )}
            <SettingRows>
              <SettingRow label="Endpoint address">
                {account.webhook_url ? (
                  <span className="flex min-w-0 items-center gap-2">
                    <code
                      className={cn(chromeText.xs, 'min-w-0 [overflow-wrap:anywhere] text-ink')}
                    >
                      {account.webhook_url}
                    </code>
                    <CopyButton value={account.webhook_url} label="Copy the endpoint address" />
                  </span>
                ) : (
                  <span className={cn(chromeText.sm, 'text-bad')}>
                    This server does not know its own address, so {connectedName} cannot reach it.
                    Ask who runs it.
                  </span>
                )}
              </SettingRow>
              <SettingRow label="Events to send" hint="Select exactly these.">
                <div className="flex flex-col items-start gap-2">
                  <ul
                    aria-label="Events to send"
                    className="m-0 flex list-none flex-col gap-0.5 p-0"
                  >
                    {account.webhook_events.map((event) => (
                      <li key={event}>
                        <code className={cn(chromeText.xs, 'text-ink')}>{event}</code>
                      </li>
                    ))}
                  </ul>
                  {account.webhook_events.length > 0 && (
                    <CopyButton
                      text="Copy webhook events"
                      value={account.webhook_events.join('\n')}
                    />
                  )}
                </div>
              </SettingRow>
              <SettingRow
                label="Signing secret"
                error={wrong?.field === 'secret' ? wrong.text : undefined}
                hint={
                  account.webhook_secret_set
                    ? 'Saved. Leave empty to keep it.'
                    : connectedCopy.webhookSecretHint
                }
              >
                {(id) => (
                  <TextInput
                    id={id}
                    type="password"
                    disabled={busy}
                    value={secret}
                    autoComplete="off"
                    spellCheck={false}
                    onChange={(e) => {
                      setWrong(null);
                      setSecret(e.target.value);
                    }}
                  />
                )}
              </SettingRow>
            </SettingRows>
            <FormCardFooter dirty={secret !== ''}>
              <Btn type="submit" variant="primary" loading={saving} disabled={busy}>
                Save the signing secret
              </Btn>
            </FormCardFooter>
          </form>
        </ErpSection>
      )}

      {account && (
        <ErpSection
          title="Step 3: Switch it on"
          description={`When a payment arrives, the invoice is marked paid, or the order is shown as paid at the till, and the money waits in Card clearing. When ${connectedName} pays out to your bank, open Finance, Bank reconciliation, and press Card payout: enter what arrived, and the rest is posted as the fee ${connectedName} kept.`}
          className={SETTINGS_COLUMN}
        >
          <SettingRows>
            <ErpSwitch
              className="settings-row"
              label="Let customers pay invoices online"
              hint={
                account.webhook_secret_set
                  ? 'A Pay button appears on the invoice your customer opens from your link or email, and on their own page.'
                  : 'Finish step 2 first.'
              }
              checked={account.pay_invoices}
              disabled={busy || !account.webhook_secret_set}
              onChange={(pay_invoices) =>
                void run(
                  () => saveOnlinePayments({ pay_invoices }),
                  pay_invoices
                    ? 'Customers can now pay invoices online'
                    : 'Customers can no longer pay invoices online',
                )
              }
            />
            <ErpSwitch
              className="settings-row"
              label="Let guests pay online orders on the page"
              hint={
                account.webhook_secret_set
                  ? 'For a restaurant that takes orders online. Then choose how guests pay in Point of sale, Online ordering. An order you decline is refunded to the guest’s card.'
                  : 'Finish step 2 first.'
              }
              checked={account.pay_orders}
              disabled={busy || !account.webhook_secret_set}
              onChange={(pay_orders) =>
                void run(
                  () => saveOnlinePayments({ pay_orders }),
                  pay_orders
                    ? 'Guests can now pay online orders on the page'
                    : 'Guests can no longer pay online orders on the page',
                )
              }
            />
          </SettingRows>
        </ErpSection>
      )}

      {account && can('payment:view') && (
        <>
          <OnlinePaymentsToCheck className={SETTINGS_COLUMN} />
          <OnlineRefundJobs className={SETTINGS_COLUMN} />
        </>
      )}

      {prompt}
      <ConfirmDialog
        open={confirmChange}
        title={`Switch to ${selectedCopy.title} ${targetMode === 'live' ? 'live' : 'test'} payments?`}
        body="Check the account before switching. Open payment pages may close and the signing secret may need to be replaced."
        confirmLabel="Switch account"
        busy={busy}
        onConfirm={() => saveKey()}
        onClose={() => setConfirmChange(false)}
      />
      <ConfirmDialog
        open={removing}
        title={`Disconnect ${connectedName}?`}
        body="Customers can no longer pay online. Payment pages that are still open are closed first. What was already paid stays in your books."
        confirmLabel="Disconnect"
        tone="danger"
        busy={busy}
        onConfirm={() =>
          void run(removeOnlinePayments, `${connectedName} is disconnected`, () => {
            setKey('');
            setMode('');
            setSecret('');
          })
        }
        onClose={() => setRemoving(false)}
      />
    </ErpStack>
  );
}
