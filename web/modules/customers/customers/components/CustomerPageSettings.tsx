import { useState, type FormEvent } from 'react';
import { ExternalLinkIcon, RefreshCcwIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  Notice,
  Skeleton,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '@erp/components/useEntityTableParams';
import {
  CUSTOMER_PAGE_KEY,
  customerPageUrl,
  getCustomerPage,
  replaceCustomerPageLink,
  saveCustomerPage,
  type CustomerPageSettings as Settings,
} from '../lib/customerPage';

/** The address customers open their page at, and, for an administrator, whether it is open. */
export function CustomerPageSettings({ onChanged }: { readonly onChanged: () => void }) {
  const page = useErpResource(CUSTOMER_PAGE_KEY, getCustomerPage);
  const saved = page.data;
  return (
    <ErpSection
      title="The page your customers open"
      description="A customer types their email address there and gets a link that works once. It shows them their own invoices, orders, purchases, points and support requests for an hour. They need no account."
      actions={
        saved && <Chip tone={saved.open ? 'good' : 'muted'}>{saved.open ? 'Open' : 'Closed'}</Chip>
      }
      padded
      stack
    >
      {page.error && !saved ? (
        <LoadFailed
          title="Could not load the customer page."
          error={page.error}
          onRetry={page.reload}
        />
      ) : !saved ? (
        <div role="status" aria-label="Loading the customer page">
          <Skeleton className="h-20 w-full" />
        </div>
      ) : (
        <PageForm
          saved={saved}
          onSaved={async (next) => {
            if (next?.link)
              await page.mutateOptimistic(next, async () => undefined, { revalidate: false });
            else page.reload();
            onChanged();
          }}
        />
      )}
    </ErpSection>
  );
}

function PageForm({
  saved,
  onSaved,
}: {
  readonly saved: Settings;
  readonly onSaved: (next: Settings) => Promise<void>;
}) {
  const can = useErpCan();
  const toast = useToast();
  const canEdit = can('customers:configure');
  const [changes, setChanges] = useState<{ open?: boolean; message?: string }>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [replacing, setReplacing] = useState(false);
  const open = changes.open ?? saved.open;
  const message = changes.message ?? saved.message;
  const dirty = open !== saved.open || message.trim() !== saved.message;
  const { prompt } = useUnsavedChanges(dirty);
  const url = customerPageUrl(saved.link, window.location.origin);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!canEdit || busy || !dirty) return;
    setBusy(true);
    setError(null);
    try {
      const next = await saveCustomerPage({ open, message });
      await onSaved(next);
      setChanges((current) =>
        current.message !== undefined && current.message !== changes.message
          ? { message: current.message }
          : {},
      );
      toast.push(open ? 'Your customer page is open.' : 'Customer page saved.', 'success');
    } catch (err) {
      setError(errorText(err, 'The customer page was not saved.'));
    } finally {
      setBusy(false);
    }
  };
  const replace = async () => {
    if (!canEdit || busy) return;
    setBusy(true);
    setError(null);
    try {
      await onSaved(await replaceCustomerPageLink());
      toast.push('The page has a new address. The old one no longer works.', 'success');
    } catch (err) {
      setError(errorText(err, 'The address was not changed.'));
    } finally {
      setBusy(false);
      setReplacing(false);
    }
  };

  return (
    <form className="flex min-w-0 flex-col gap-4" onSubmit={(event) => void save(event)}>
      {error && <ErpFormError>{error}</ErpFormError>}
      {!saved.emails_on && (
        <Notice
          compact
          badge="Email is not set up"
          badgeTone="warning"
          title="Nobody can be let in yet"
          description="The links go out by email, and this server cannot send any. Ask whoever runs it to set email up."
        />
      )}
      {url ? (
        <div className="flex flex-wrap items-center gap-2">
          <code dir="ltr" className={cn(chromeText.sm, 'min-w-0 break-all text-ink')}>
            {url}
          </code>
          <CopyButton value={url} label="Copy the page’s address" text="Copy" />
          {saved.open && (
            <a
              href={url}
              target="_blank"
              rel="noreferrer"
              className={cn(
                chromeText.xs,
                'inline-flex items-center gap-1 text-accent hover:underline',
              )}
            >
              <ExternalLinkIcon aria-hidden="true" className="size-3" />
              Open it
            </a>
          )}
          {canEdit && (
            <Btn
              size="xs"
              variant="quiet"
              icon={<RefreshCcwIcon aria-hidden="true" className="size-3" />}
              disabled={busy}
              onClick={() => setReplacing(true)}
            >
              New address
            </Btn>
          )}
        </div>
      ) : (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          {canEdit
            ? 'The page gets its address when you save it.'
            : 'The page was never opened. An administrator of the company can open it.'}
        </p>
      )}
      {canEdit && (
        <>
          <ErpSwitch
            label="Let customers open their page"
            hint="Off: nobody gets in, and visits that are going on end."
            checked={open}
            disabled={busy}
            onChange={(next) => setChanges((prev) => ({ ...prev, open: next }))}
          />
          <Field label="A word to your customers" hint="Shown above the email field.">
            <TextArea
              rows={2}
              maxLength={500}
              disabled={busy}
              value={message}
              placeholder="e.g. Use the address we send your invoices to."
              onChange={(e) => setChanges((prev) => ({ ...prev, message: e.target.value }))}
            />
          </Field>
          <Btn
            type="submit"
            variant="primary"
            className="w-fit"
            disabled={!dirty}
            loading={busy && !replacing}
          >
            Save
          </Btn>
        </>
      )}
      <ConfirmDialog
        open={replacing}
        title="Give the page a new address?"
        body="The current address stops working at once, wherever you printed or shared it. Links already emailed to customers stop working too."
        confirmLabel="Make a new address"
        cancelLabel="Keep this one"
        tone="danger"
        busy={busy}
        onConfirm={() => void replace()}
        onClose={() => setReplacing(false)}
      />
      {prompt}
    </form>
  );
}
