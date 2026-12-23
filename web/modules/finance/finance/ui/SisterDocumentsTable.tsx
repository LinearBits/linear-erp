import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Btn, Chip, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { formatDate, formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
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
}: {
  readonly rows: readonly SisterDocumentRow[];
  readonly tenantId: string;
  readonly canDraft: boolean;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState('');
  const [error, setError] = useState<string | null>(null);

  const draft = async (row: SisterDocumentRow) => {
    if (busy || !row.invoice) return;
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
      {error && <ErpFormError className="m-3">{error}</ErpFormError>}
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
            {rows.map((row) => {
              const state = SISTER_STATES[row.state];
              const doc = row.invoice ?? row.bill;
              const out = row.direction === 'out';
              return (
                <tr
                  key={`${row.direction}-${doc?.id}`}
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
                        disabled={busy !== ''}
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
    </>
  );
}
