import { useState } from 'react';
import { Link2Icon, SettingsIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  createDocumentLink,
  documentLinksKey,
  listDocumentLinks,
  revokeDocumentLink,
  type DocumentLink,
  type LinkedDocument,
} from '@erp-platform/api/documentLinks';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatDate, formatDateTime } from '@erp/kit/format';
import { canReadModuleSettings } from '@erp/kit/settingsPermissions';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from './ButtonLink';
import { LoadFailed } from './CommerceBlocks';
import { CopyButton } from './CopyButton';
import { ErpFormError } from './ErpFormError';
import { ErpSection } from './PageKit';
import { ConfirmDialog, Sheet } from './Sheet';
import { errorText } from './useEntityTableParams';

type Made = Awaited<ReturnType<typeof createDocumentLink>>;

/** Gives a document a link that opens it without an account, and shows who used one. */
export function ShareLinkButton({
  document,
  id,
  title,
  canShare,
  size,
}: LinkedDocument & {
  readonly title: string;
  /** May make and revoke links, not only see them. */
  readonly canShare: boolean;
  readonly size?: 'sm' | undefined;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Btn
        variant="ghost"
        {...(size ? { size } : {})}
        icon={<Link2Icon className="size-3.5" />}
        onClick={() => setOpen(true)}
      >
        Share link
      </Btn>
      {open && (
        <ShareLinkSheet
          document={document}
          id={id}
          title={title}
          canShare={canShare}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function ShareLinkSheet({
  document,
  id,
  title,
  canShare,
  onClose,
}: LinkedDocument & {
  readonly title: string;
  readonly canShare: boolean;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const links = useErpResource(documentLinksKey({ document, id }), (signal) =>
    listDocumentLinks({ document, id }, signal),
  );
  const [made, setMade] = useState<Made | null>(null);
  const [making, setMaking] = useState(false);
  const [ending, setEnding] = useState<DocumentLink | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const make = async () => {
    setMaking(true);
    setError(null);
    try {
      setMade(await createDocumentLink({ document, id }));
      links.reload();
    } catch (err) {
      setError(errorText(err, 'The link was not made.'));
    } finally {
      setMaking(false);
    }
  };
  const revoke = async () => {
    if (!ending) return;
    setBusy(true);
    setError(null);
    try {
      await revokeDocumentLink(ending.id);
      toast.push('The link no longer works', 'success');
      if (made?.id === ending.id) setMade(null);
      links.reload();
    } catch (err) {
      setError(errorText(err, 'The link was not revoked.'));
    } finally {
      setEnding(null);
      setBusy(false);
    }
  };

  const data = links.data;
  return (
    <Sheet open onClose={onClose} title="Links for the customer" subtitle={title}>
      {links.error && !data ? (
        <LoadFailed what="the links" error={links.error} onRetry={links.reload} />
      ) : !data ? (
        <div role="status" aria-label="Loading the links" className="flex flex-col gap-3">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-20 w-full" />
        </div>
      ) : (
        <div className="flex min-w-0 flex-col gap-4">
          {error && <ErpFormError>{error}</ErpFormError>}
          {!data.enabled ? (
            <EmptyState
              icon={<Link2Icon />}
              title="Links are switched off"
              hint="While they are off no link opens anything. Switch them on in Settings > Sales & CRM."
              action={
                canReadModuleSettings('sales', can) ? (
                  <ButtonLink
                    to={erpModulePath('settings', 'configure/sales')}
                    icon={<SettingsIcon className="size-3.5" />}
                  >
                    Open settings
                  </ButtonLink>
                ) : undefined
              }
            />
          ) : canShare ? (
            <NewLink made={made} making={making} onMake={() => void make()} />
          ) : null}
          {data.links.length > 0 ? (
            <ul aria-label="Links" className="m-0 flex list-none flex-col gap-2 p-0">
              {data.links.map((link) => (
                <LinkRow
                  key={link.id}
                  link={link}
                  enabled={data.enabled}
                  onRevoke={canShare ? () => setEnding(link) : null}
                />
              ))}
            </ul>
          ) : (
            data.enabled && (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
                No link was made yet. Emailing the document also makes one.
              </p>
            )
          )}
        </div>
      )}
      <ConfirmDialog
        open={ending !== null}
        title="Revoke this link?"
        body="It stops working at once, also for a customer who has it open. A new link can be made at any time."
        confirmLabel="Revoke"
        tone="danger"
        busy={busy}
        onConfirm={() => void revoke()}
        onClose={() => setEnding(null)}
      />
    </Sheet>
  );
}

function NewLink({
  made,
  making,
  onMake,
}: {
  readonly made: Made | null;
  readonly making: boolean;
  readonly onMake: () => void;
}) {
  if (!made)
    return (
      <div className="flex flex-col items-start gap-2">
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          Anyone who has the link can open this document, without an account.
        </p>
        <Btn variant="primary" loading={making} onClick={onMake}>
          Make a link
        </Btn>
      </div>
    );
  return (
    <div role="status" className="flex flex-col gap-2 rounded-md border border-edge p-3">
      <Field label="New link" hint="Copy it now. It is not shown again.">
        <TextInput readOnly dir="ltr" value={made.url} onFocus={(event) => event.target.select()} />
      </Field>
      <CopyButton value={made.url} label="Copy the link" text="Copy link" className="w-fit" />
    </div>
  );
}

function stateOf(link: DocumentLink, enabled: boolean) {
  if (link.revoked_at) return { label: 'Revoked', tone: 'muted', works: false } as const;
  if (Date.parse(link.expires_at) <= Date.now())
    return { label: 'Expired', tone: 'muted', works: false } as const;
  return enabled
    ? ({ label: 'Works', tone: 'good', works: true } as const)
    : ({ label: 'Switched off', tone: 'warn', works: true } as const);
}

function LinkRow({
  link,
  enabled,
  onRevoke,
}: {
  readonly link: DocumentLink;
  readonly enabled: boolean;
  readonly onRevoke: (() => void) | null;
}) {
  const state = stateOf(link, enabled);
  return (
    <li className="flex min-w-0 flex-col gap-1.5 rounded-md border border-edge p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className={cn(chromeText.sm, 'min-w-0 font-medium wrap-anywhere text-ink')}>
          {link.sent_to ? `Emailed to ${link.sent_to}` : 'Made to share'}
        </span>
        <Chip tone={state.tone}>{state.label}</Chip>
      </div>
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {`Made ${formatDateTime(link.created_at)}`}
        {link.revoked_at
          ? `, revoked ${formatDateTime(link.revoked_at)}`
          : `, ends ${formatDateTime(link.expires_at)}`}
      </p>
      {link.period_from && link.period_to && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          {`${formatDate(link.period_from)} to ${formatDate(link.period_to)}`}
        </p>
      )}
      <QuotationDecision link={link} />
      {link.opens.length === 0 ? (
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>Not opened yet</p>
      ) : (
        <ul aria-label="Opened by" className="m-0 flex list-none flex-col gap-1 p-0">
          {link.opens.map((open, index) => (
            <li key={index} className={cn(chromeText.sm, 'wrap-anywhere text-ink2')}>
              {[open.device, open.ip_address].filter(Boolean).join(', ')}
              <span className="block text-ink3">
                {`Opened ${countOf(open.times, 'time')}, last ${formatDateTime(open.last_opened_at)}`}
              </span>
            </li>
          ))}
        </ul>
      )}
      {state.works && onRevoke && (
        <Btn variant="ghost" size="sm" className="w-fit" onClick={onRevoke}>
          Revoke
        </Btn>
      )}
    </li>
  );
}

/** What the customer answered to a quotation through the link. */
function QuotationDecision({ link }: { readonly link: DocumentLink }) {
  if (!link.decision || !link.decided_at) return null;
  return (
    <div className={cn(chromeText.sm, 'flex flex-col gap-1 wrap-anywhere text-ink')}>
      <p className="m-0">
        {`${link.decision === 'accepted' ? 'Accepted' : 'Declined'} by `}
        <bdi className="font-medium">{link.decided_name}</bdi>
        {` on ${formatDateTime(link.decided_at)}`}
        {link.decided_ip ? ` from ${link.decided_ip}` : ''}
      </p>
      {link.decision_note && (
        <p dir="auto" className="m-0 whitespace-pre-line text-ink2">
          {link.decision_note}
        </p>
      )}
    </div>
  );
}

/** The customer's own answer, on the quotation it was given to. */
export function QuotationAnswerSection({ id }: { readonly id: string }) {
  const links = useErpResource(documentLinksKey({ document: 'quotation', id }), (signal) =>
    listDocumentLinks({ document: 'quotation', id }, signal),
  );
  const answered = links.data?.links.find((link) => link.decision);
  if (!answered && !links.error) return null;
  return (
    <ErpSection title="Customer’s answer" level={3} flush padded>
      {answered ? (
        <QuotationDecision link={answered} />
      ) : (
        <LoadFailed quiet what="the answer" error={links.error} onRetry={links.reload} />
      )}
    </ErpSection>
  );
}
