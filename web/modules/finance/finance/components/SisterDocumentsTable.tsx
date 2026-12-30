import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { formatDate, formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { SearchField } from '@erp/components/HubParts';
import { ErpToolbar } from '@erp/components/PageKit';
import {
  draftedMessage,
  draftSisterBill,
  SISTER_STATES,
  sisterPaperPath,
  type SisterPaper,
} from '@erp/components/SisterDocument';
import type { SisterDocumentRow } from '../lib/betweenCompanies';
import { openItemPath } from '../lib/links';
import { CELL, HEAD_CELL } from './ReportParts';

/** The invoices between two companies whose two sides do not say the same. */
export function SisterDocumentsTable({
  rows,
  tenantId,
  canDraft,
  ready,
}: {
  readonly rows: readonly SisterDocumentRow[];
  readonly tenantId: string;
  readonly canDraft: boolean;
  readonly ready: boolean;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [issue, setIssue] = useState('');
  const term = query.trim().toLowerCase();
  const states = [...new Set(rows.map((row) => row.state))];
  const visible = rows.filter(
    (row) =>
      (!issue || row.state === issue) &&
      (!term ||
        [row.name, row.invoice?.number, row.bill?.number].some((value) =>
          value?.toLowerCase().includes(term),
        )),
  );

  const draft = async (row: SisterDocumentRow) => {
    if (busy || !row.invoice || !ready) return;
    setBusy(row.invoice.id);
    setError(null);
    try {
      const drafted = await draftSisterBill(
        row.invoice.id,
        row.direction === 'in' ? row.company_id : undefined,
      );
      toast.push(
        row.direction === 'in' && !drafted.already_there
          ? 'Drafted. Issue it under Supplier bills when it is right.'
          : draftedMessage(drafted),
        'success',
      );
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'It was not drafted. Try again.',
      );
    } finally {
      setBusy('');
    }
  };

  const paper = (doc: SisterPaper | null, ours: boolean, companyId: string) => {
    if (!doc) return <span className="text-ink3">None</span>;
    const to = ours
      ? openItemPath({ kind: 'invoice', type: doc.type, id: doc.id })
      : sisterPaperPath(doc, tenantId, companyId);
    return (
      <span className="flex flex-col">
        <Link
          to={to}
          className={cn(
            focusRing,
            'self-start rounded font-medium text-[var(--eh-ink)] hover:underline',
          )}
        >
          {doc.number || 'Draft'}
        </Link>
        <span className="erp-num text-ink2">{formatMoney(doc.total, doc.currency)}</span>
      </span>
    );
  };

  return (
    <>
      <ErpToolbar
        label="Invoice differences"
        start={
          <>
            <SearchField
              label="Search invoice differences"
              placeholder="Company, invoice or bill"
              value={query}
              onChange={setQuery}
            />
            <select
              className={cn(INPUT_CLS, 'w-auto max-w-full')}
              aria-label="Invoice issue"
              value={issue}
              onChange={(event) => setIssue(event.target.value)}
            >
              <option value="">All issues</option>
              {states.map((state) => (
                <option key={state} value={state}>
                  {SISTER_STATES[state].label}
                </option>
              ))}
            </select>
            {(issue || term) && (
              <Btn
                size="xs"
                variant="quiet"
                onClick={() => {
                  setQuery('');
                  setIssue('');
                }}
              >
                Clear invoice filters
              </Btn>
            )}
          </>
        }
      />
      {error && <ErpFormError className="m-3">{error}</ErpFormError>}
      {visible.length === 0 ? (
        <p role="status" className={cn(chromeText.sm, 'm-0 px-3 py-4 text-ink3')}>
          No matching invoices in this list.
        </p>
      ) : (
        <div className="overflow-x-auto">
          <table aria-label="Invoices that do not match" className="w-full min-w-[42rem]">
            <thead>
              <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
                {['Company', 'Date', 'Invoice', 'Bill', 'State'].map((title) => (
                  <th key={title} scope="col" className={HEAD_CELL}>
                    {title}
                  </th>
                ))}
                <th scope="col" className={HEAD_CELL}>
                  <span className="sr-only">Action</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {visible.map((row) => {
                const state = SISTER_STATES[row.state];
                const doc = row.invoice ?? row.bill;
                const out = row.direction === 'out';
                return (
                  <tr
                    key={`${row.company_id}-${row.direction}-${doc?.id}`}
                    className={cn(chromeText.sm, 'border-b border-edge align-top last:border-0')}
                  >
                    <th scope="row" className={cn(CELL, 'text-start font-normal text-ink')}>
                      {row.name}
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {out ? 'You invoiced it' : 'It invoiced you'}
                      </span>
                    </th>
                    <td className={cn(CELL, 'whitespace-nowrap')}>{doc && formatDate(doc.date)}</td>
                    <td className={CELL}>{paper(row.invoice, out, row.company_id)}</td>
                    <td className={CELL}>{paper(row.bill, !out, row.company_id)}</td>
                    <td className={CELL}>
                      <Chip tone={state.tone}>{state.label}</Chip>
                    </td>
                    <td className={cn(CELL, 'text-end')}>
                      {row.state === 'no_bill' && row.invoice && (canDraft || out) && (
                        <Btn
                          size="xs"
                          variant="ghost"
                          loading={busy === row.invoice.id}
                          disabled={busy !== '' || !ready}
                          aria-label={`Draft the bill of ${row.invoice.number}`}
                          onClick={() => void draft(row)}
                        >
                          Draft the bill
                        </Btn>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
