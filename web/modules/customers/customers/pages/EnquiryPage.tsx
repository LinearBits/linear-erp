import { useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightCircleIcon, MessageCircleQuestionIcon, PencilIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf, localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { fetchEntitiesById, getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { QuickActionSheet } from '@erp/components/QuickActionSheet';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { ConvertEnquirySheet } from '../components/ConvertEnquirySheet';
import { NextStepSheet } from '../components/NextStepSheet';
import { DateText } from '../components/ListParts';
import { enquiriesSurface } from '../surfaces/enquiriesSurface';
import { num, text } from '../lib/customer360';
import { profilePath } from '../lib/format';

const LIST = erpModulePath('customers', 'enquiries');

function labelOf(field: string, value: string): string {
  const options = enquiriesSurface.fields.find((f) => f.key === field)?.options ?? [];
  return options.find((o) => o.value === value)?.label ?? value;
}

const CHIP = { quoted: 'warn', won: 'good', lost: 'bad' } as const;

/** `/erp/customers/enquiry?id=…`: one enquiry, and what is made of it. */
export default function EnquiryPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  return id ? <EnquiryScreen key={id} id={id} /> : <Frame>{missing('No enquiry chosen')}</Frame>;
}

function Frame({ children }: { readonly children: ReactNode }) {
  return (
    <ErpPage size="default" icon={MessageCircleQuestionIcon} eyebrow="Customers" title="Enquiry">
      {children}
    </ErpPage>
  );
}

const missing = (title: string) => (
  <EmptyState
    icon={<MessageCircleQuestionIcon />}
    title={title}
    hint="Open one from the list of enquiries."
    action={<ButtonLink to={LIST}>All enquiries</ButtonLink>}
  />
);

function EnquiryScreen({ id }: { readonly id: string }) {
  const can = useErpCan();
  const currency = useErpCurrency();
  const [converting, setConverting] = useState(false);
  const [scheduling, setScheduling] = useState(false);
  const [changingStage, setChangingStage] = useState(false);
  const enquiry = useErpResource(`entity:CustomerEnquiry:record:${id}`, (signal) =>
    getEntity('CustomerEnquiry', id, signal),
  );
  const row = enquiry.data;
  const ownerId = text(row?.['owner_id']);
  const owner = useErpResource(
    ownerId && can('users:view') ? `entity:User:enquiry-owner:${ownerId}` : null,
    async (signal) => text((await fetchEntitiesById('User', [ownerId], signal))[0]?.['full_name']),
  );
  if (!row) {
    return (
      <Frame>
        {enquiry.errorStatus === 404 ? (
          missing('This enquiry was not found')
        ) : enquiry.error ? (
          <LoadFailed
            title="Could not load this enquiry."
            error={enquiry.error}
            onRetry={enquiry.reload}
          />
        ) : (
          <Skeleton ariaLabel="Loading the enquiry" className="h-64" />
        )}
      </Frame>
    );
  }
  const status = text(row['status']);
  const canEdit = can('customerenquiry:edit');
  const open = ['new', 'contacted', 'quoted'].includes(status);
  const today = localIsoDay();
  const due = isoDayOf(row['next_step_on']) ?? '';
  const customerId = text(row['customer_id']);
  const quotationId = text(row['quotation_id']);
  const mayConvert =
    canEdit && status !== 'lost' && (!customerId || (!quotationId && can('quotations:create')));
  const phone = text(row['phone']);
  const email = text(row['email']);
  const terms: readonly (readonly [string, ReactNode])[] = [
    ['Who asked', text(row['person_name'])],
    ['Business', text(row['organisation'])],
    ['Phone', phone && <a href={`tel:${phone.replace(/\s/g, '')}`}>{phone}</a>],
    [
      'Email',
      email && (
        <a className="break-all" href={`mailto:${email}`}>
          {email}
        </a>
      ),
    ],
    ['How they reached you', labelOf('source', text(row['source']))],
    [
      'May be worth',
      row['expected_value'] != null && formatMoney(num(row['expected_value']), currency),
    ],
    ['Who answers', owner.data],
    ['Next step', text(row['next_step'])],
    [
      'Do it on',
      due && (
        <>
          <DateText value={due} />
          {open && due <= today && (
            <Chip icon={null} tone={due < today ? 'bad' : 'warn'}>
              {due < today ? 'Overdue' : 'Today'}
            </Chip>
          )}
        </>
      ),
    ],
    [
      'Customer',
      customerId && can('customers:view') && (
        <Link to={profilePath(customerId)}>Open the customer</Link>
      ),
    ],
    [
      'Quotation',
      quotationId && can('quotations:view') && (
        <Link to={`${erpModulePath('sales', 'quotation')}?id=${encodeURIComponent(quotationId)}`}>
          {text(row['quotation_number']) || 'Open the quotation'}
        </Link>
      ),
    ],
    ['Why it was lost', text(row['lost_reason'])],
    ['Asked', <Timestamp key="asked" value={row['created_at']} />],
    ['Closed', row['closed_at'] != null && <Timestamp value={row['closed_at']} />],
    ['Notes', text(row['notes'])],
  ];

  return (
    <ErpPage
      size="default"
      icon={MessageCircleQuestionIcon}
      eyebrow="Enquiry"
      title={text(row['title']) || 'Enquiry'}
      actions={
        <>
          <RefreshButton
            loading={enquiry.loading}
            onClick={enquiry.reload}
            updatedAt={enquiry.updatedAt}
          />
          <ButtonLink
            variant="quiet"
            to={`${LIST}?record=${encodeURIComponent(id)}`}
            icon={<PencilIcon className="size-3.5" />}
          >
            {canEdit && open ? 'Edit enquiry' : 'Details'}
          </ButtonLink>
          {canEdit && (
            <Btn variant="quiet" onClick={() => setChangingStage(true)}>
              {open ? 'Close enquiry' : 'Reopen enquiry'}
            </Btn>
          )}
          {canEdit && open && (
            <Btn variant="quiet" onClick={() => setScheduling(true)}>
              {due ? 'Reschedule follow-up' : 'Plan follow-up'}
            </Btn>
          )}
          {mayConvert && (
            <Btn
              variant="primary"
              icon={<ArrowRightCircleIcon className="size-3.5" />}
              onClick={() => setConverting(true)}
            >
              {customerId ? 'Start a quotation' : 'Make them a customer'}
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <RecordAutomationBar
          entity="CustomerEnquiry"
          recordId={id}
          recordLabel={text(row['title'])}
          record={row}
        />
        <ErpSection
          title="What we know"
          padded
          actions={
            <Chip tone={CHIP[status as keyof typeof CHIP] ?? 'neutral'} icon={null}>
              {labelOf('status', status)}
            </Chip>
          }
        >
          <dl
            className={cn(
              chromeText.sm,
              'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-ink',
            )}
          >
            {terms
              .filter(([, value]) => Boolean(value))
              .map(([label, value]) => (
                <div key={label} className="contents">
                  <dt className="text-ink3">{label}</dt>
                  <dd className="m-0 min-w-0 whitespace-pre-line break-words">{value}</dd>
                </div>
              ))}
          </dl>
        </ErpSection>
      </ErpStack>
      {converting && <ConvertEnquirySheet record={row} onClose={() => setConverting(false)} />}
      {scheduling && canEdit && open && (
        <NextStepSheet
          scheduling
          item={{
            kind: 'enquiry',
            id,
            name: text(row['person_name']) || text(row['organisation']),
            about: text(row['title']),
            due_on: due,
            todo: text(row['next_step']),
          }}
          today={today}
          onClose={() => setScheduling(false)}
        />
      )}
      {changingStage && canEdit && (
        <QuickActionSheet
          record={row}
          entity={enquiriesSurface.entity}
          resource={enquiriesSurface.resource}
          title={text(row['title']) || 'Enquiry'}
          fields={[]}
          refLabels={new Map()}
          actions={enquiriesSurface.actions ?? []}
          onDone={enquiry.reload}
          onClose={() => setChangingStage(false)}
        />
      )}
    </ErpPage>
  );
}
