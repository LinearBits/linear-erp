import { useState } from 'react';
import { Btn, Chip, chromeText, cn, Field, focusRing, TextArea } from '@linearbits/sdk/ui';
import { Link } from 'react-router-dom';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatDate, formatMoney } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { financePath, journalPath, trialBalancePath } from '../lib/links';
import type { OpeningBalances, OpeningDocument, OpeningLine } from '../lib/openingBalances';
import { Notice } from './Notice';

const LINK = cn(focusRing, 'rounded text-[var(--eh-ink,var(--accent))] hover:underline');

/** Opening balances that are in the books: what was entered, and where it went. */
export function OpeningPosted({
  set,
  money,
}: {
  readonly set: OpeningBalances;
  readonly money: (value: number) => string;
}) {
  const lines = set.lines ?? [];
  const documents = set.documents ?? [];
  const lineColumns: DataTableColumn<OpeningLine>[] = [
    {
      key: 'account',
      header: 'Account',
      render: (l) => `${l.account_code ?? ''} ${l.account_name ?? ''}`.trim() || l.label || '',
    },
    {
      key: 'debit',
      header: 'Debit',
      align: 'right',
      render: (l) => (l.debit ? money(l.debit) : ''),
    },
    {
      key: 'credit',
      header: 'Credit',
      align: 'right',
      render: (l) => (l.credit ? money(l.credit) : ''),
    },
  ];
  const documentColumns: DataTableColumn<OpeningDocument>[] = [
    { key: 'party', header: 'Customer or supplier', render: (d) => d.party_name || d.label || '' },
    { key: 'number', header: 'Number', render: (d) => d.number },
    {
      key: 'kind',
      header: 'Type',
      render: (d) => (
        <Chip tone="muted" icon={null}>
          {d.kind === 'credit' ? 'Credit' : d.side === 'receivable' ? 'Invoice' : 'Bill'}
        </Chip>
      ),
    },
    { key: 'date', header: 'Date', render: (d) => dayMediumLabel(d.date.slice(0, 10)) },
    {
      key: 'amount',
      header: 'Open on that day',
      align: 'right',
      render: (d) => formatMoney(d.amount, d.currency || set.currency),
    },
  ];
  return (
    <ErpStack>
      <ErpSection title="In the books">
        <p className={cn(chromeText.sm, 'm-0 px-3 py-2 text-ink2')}>
          Your opening balances are dated {dayMediumLabel(set.cutover_date.slice(0, 10))}
          {set.posted_at ? ` and were posted ${formatDate(set.posted_at)}` : ''}. See them on the{' '}
          <Link
            className={LINK}
            to={trialBalancePath(set.cutover_date.slice(0, 10), set.cutover_date.slice(0, 10))}
          >
            trial balance of that day
          </Link>
          {set.journal_id && (
            <>
              {' '}
              or open{' '}
              <Link className={LINK} to={journalPath(set.journal_id)}>
                their journal
              </Link>
            </>
          )}
          . Payments for the documents are recorded under{' '}
          <Link className={LINK} to={financePath('receivables')}>
            receivables
          </Link>{' '}
          and{' '}
          <Link className={LINK} to={financePath('payables')}>
            payables
          </Link>
          .
        </p>
      </ErpSection>
      <ErpSection title="Trial balance" count={lines.length}>
        <DataTable
          label="Trial balance as entered"
          columns={lineColumns}
          rows={lines}
          rowKey={(l) => `${l.account_id ?? l.label}-${l.debit}-${l.credit}`}
          empty={{ title: 'No accounts were entered' }}
        />
      </ErpSection>
      <ErpSection title="Unpaid documents" count={documents.length}>
        <DataTable
          label="Unpaid documents as entered"
          columns={documentColumns}
          rows={documents}
          rowKey={(d) => `${d.side}-${d.party_id}-${d.kind}-${d.number}`}
          empty={{ title: 'No unpaid documents were entered' }}
        />
      </ErpSection>
    </ErpStack>
  );
}

/** Asks why posted opening balances are taken back. */
export function ReverseOpeningSheet({
  set,
  busy,
  error,
  onReverse,
  onClose,
}: {
  readonly set: OpeningBalances;
  readonly busy: boolean;
  readonly error: string | null;
  readonly onReverse: (reason: string) => void;
  readonly onClose: () => void;
}) {
  const [reason, setReason] = useState('');
  const documents = (set.documents ?? []).length;
  return (
    <Sheet
      open
      onClose={onClose}
      dirty={reason.trim() !== ''}
      busy={busy}
      title="Take the opening balances back"
      subtitle={`Dated ${dayMediumLabel(set.cutover_date.slice(0, 10))}`}
      footer={
        <>
          <SheetCancel />
          <Btn
            variant="danger"
            loading={busy}
            disabled={!reason.trim()}
            onClick={() => onReverse(reason.trim())}
          >
            {busy ? 'Taking back…' : 'Take back'}
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {error && <Notice>{error}</Notice>}
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          Everything they posted is reversed on the same day
          {documents > 0
            ? ` and their ${countOf(documents, 'invoice or bill', 'invoices and bills')} removed`
            : ''}
          . The figures stay here as a draft, so you can correct them and post again. It is not
          possible once one of the documents has been paid or credited.
        </p>
        <Field label="Reason" required hint="Kept with the reversal for whoever checks the books.">
          <TextArea
            placeholder="The bank balance was typed with a wrong digit."
            value={reason}
            maxLength={500}
            rows={3}
            required
            onChange={(e) => setReason(e.target.value)}
          />
        </Field>
      </div>
    </Sheet>
  );
}
