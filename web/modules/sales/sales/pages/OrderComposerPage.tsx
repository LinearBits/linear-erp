import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { FilePlus2Icon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { getEntity } from '@erp-platform/api/client';
import { readUnlessRefused } from '@erp-platform/api/optionalRead';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed as ReadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { useReviewResource } from '@erp/components/useReviewResource';
import { DOCUMENT_SPECS, documentPath, documentTitle } from '../lib/documents';
import {
  DOC_KINDS,
  docKindOf,
  draftFromRecord,
  emptyDraft,
  isCopyable,
  isEditable,
  KIND_OPTIONS,
  type DocKind,
} from '../lib/orderComposer';
import { nextKey } from '../lib/priceListItems';
import { ComposerForm } from '../components/ComposerForm';

/**
 * Writes a sales document: `?type=` starts a new one, `?type=&id=` edits a
 * saved draft, `?type=&copy=` starts a new one from a saved one.
 */
export default function OrderComposerPage() {
  const [search] = useSearchParams();
  const kind = docKindOf(search.get('type'));
  const id = (search.get('id') ?? '').trim();
  const copy = (search.get('copy') ?? '').trim();
  if (id) return <SavedDocument key={`${kind}:${id}`} kind={kind} id={id} copy={false} />;
  if (copy) return <SavedDocument key={`copy:${kind}:${copy}`} kind={kind} id={copy} copy />;
  return <NewDocument requested={kind} />;
}

function useCompanyRow() {
  const company = useErpCompany();
  return useReviewResource(company?.id ? `entity:Company:composer:${company.id}` : null, (signal) =>
    readUnlessRefused(getEntity('Company', company?.id ?? '', signal)),
  );
}

function CompanyReadFailed({ read }: { readonly read: ReturnType<typeof useCompanyRow> }) {
  if (!read.error || read.data !== undefined) return null;
  return (
    <ReadFailed
      quiet
      className="mb-3"
      what="the currencies this company sells in"
      error={read.error}
      onRetry={read.reload}
    />
  );
}

function NewDocument({ requested }: { readonly requested: DocKind }) {
  const can = useErpCan();
  const currency = useErpCurrency() ?? '';
  const company = useCompanyRow();
  const kinds = useMemo(
    () => KIND_OPTIONS.filter((k) => can(`${DOC_KINDS[k].resource}:create`)),
    [can],
  );
  const [kind, setKind] = useState<DocKind>(() =>
    kinds.includes(requested) ? requested : (kinds[0] ?? requested),
  );

  if (kinds.length === 0) {
    return (
      <ErpPage size="default" icon={FilePlus2Icon} eyebrow="Sales" title="New sales document">
        <p className={cn(chromeText.sm, 'text-ink3')}>
          Your role cannot create quotations, sales orders, or invoices. Ask an administrator for
          access.
        </p>
      </ErpPage>
    );
  }
  return (
    <ErpPage
      size="default"
      icon={FilePlus2Icon}
      eyebrow="Sales"
      title="New sales document"
      description="Compose multi-line quotations, sales orders, or invoices with automatic totals."
      actions={
        <>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'pricing.resolve', title: 'Pricing resolution' }}
          >
            Pricing flow
          </LogicFlowButton>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'sales.credit_check', title: 'Sales credit check' }}
          >
            Credit check flow
          </LogicFlowButton>
        </>
      }
    >
      <CompanyReadFailed read={company} />
      <ComposerForm
        key={currency}
        kind={kind}
        kinds={kinds}
        onKind={setKind}
        start={emptyDraft(currency)}
        editing={null}
        company={company.data}
        currency={currency}
        onReload={() => undefined}
      />
    </ErpPage>
  );
}

function SavedDocument({
  kind,
  id,
  copy,
}: {
  readonly kind: DocKind;
  readonly id: string;
  readonly copy: boolean;
}) {
  const can = useErpCan();
  const currency = useErpCurrency() ?? '';
  const company = useCompanyRow();
  const { label, page, resource } = DOC_KINDS[kind];
  const noun = label.toLowerCase();
  // Read afresh every time the form opens: a save names the version it was
  // edited from, and a cached copy may be behind.
  const [reading, setReading] = useState(() => nextKey('composer'));
  const saved = useReviewResource(`entity:${kind}:${reading}:${id}`, (signal) =>
    getEntity(kind, id, signal),
  );
  const [opened, setOpened] = useState<{ reading: string; record: typeof saved.data } | null>(null);
  if (saved.data && !saved.loading && opened?.reading !== reading)
    setOpened({ reading, record: saved.data });
  const record = opened?.reading === reading ? opened.record : undefined;
  const allowed = can(`${resource}:${copy ? 'create' : 'edit'}`);
  const title = copy ? `New ${noun} from a copy` : `Edit ${noun}`;

  if (!record || !allowed || !(copy ? isCopyable(kind, record) : isEditable(kind, record))) {
    return (
      <ErpPage size="default" icon={FilePlus2Icon} eyebrow="Sales" title={title}>
        {!allowed ? (
          <p className={cn(chromeText.sm, 'text-ink3')}>
            {`Your role cannot ${copy ? 'create' : 'edit'} ${noun}s. Ask an administrator for access.`}
          </p>
        ) : record ? (
          <EmptyState
            title={`This ${noun} can no longer be ${copy ? 'copied' : 'edited'}`}
            hint={
              copy
                ? 'It has no lines of its own to copy.'
                : `Only a ${DOC_KINDS[kind].draft} ${noun} can change. Copy it to start a new one.`
            }
            action={<ButtonLink to={documentPath(page, id)}>{`Open the ${noun}`}</ButtonLink>}
          />
        ) : saved.error ? (
          <LoadFailed
            title={`Could not load this ${noun}.`}
            error={saved.error}
            onRetry={saved.reload}
          />
        ) : (
          <div role="status" aria-label={`Loading the ${noun}`}>
            <Skeleton className="h-96 w-full" />
          </div>
        )}
      </ErpPage>
    );
  }
  return (
    <ErpPage
      size="default"
      icon={FilePlus2Icon}
      eyebrow="Sales"
      title={title}
      description={`${copy ? 'From ' : ''}${documentTitle(DOCUMENT_SPECS[page], record)}`}
      actions={
        <>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'pricing.resolve', title: 'Pricing resolution' }}
          >
            Pricing flow
          </LogicFlowButton>
          <LogicFlowButton
            target={{ kind: 'rule', id: 'sales.credit_check', title: 'Sales credit check' }}
          >
            Credit check flow
          </LogicFlowButton>
        </>
      }
    >
      <CompanyReadFailed read={company} />
      <ComposerForm
        key={reading}
        kind={kind}
        kinds={[]}
        onKind={() => undefined}
        start={draftFromRecord(kind, record, copy, currency)}
        editing={copy ? null : record}
        company={company.data}
        currency={currency}
        onReload={() => setReading(nextKey('composer'))}
      />
    </ErpPage>
  );
}
