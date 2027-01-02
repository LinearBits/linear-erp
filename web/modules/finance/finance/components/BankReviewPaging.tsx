import { useEffect, useRef, useState } from 'react';
import { Btn, Pager, useToast } from '@linearbits/sdk/ui';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { csvFileName, toCsv } from '@erp/kit/csv';
import { callErpFunction } from '@erp-platform/api/client';
import { saveBlob } from '@erp-platform/api/attachments';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { BankReconciliation, BankReviewPage, BankStatementLine } from '../lib/bankStatement';

export type LineFilter = 'all' | 'unmatched' | 'matched' | 'suggested' | 'rules';

export function lineFilter(value: string | null): LineFilter {
  return value === 'matched' || value === 'unmatched' || value === 'suggested' || value === 'rules'
    ? value
    : 'all';
}

const REVIEW_SIZE = 100;
const MANUAL_SIZE = 60;

interface Period {
  readonly account_id: string;
  readonly from: string;
  readonly to: string;
}

interface ReviewRequest extends Period {
  readonly statement_filter: string;
  readonly statement_search: string;
  readonly ledger_search: string;
  readonly open_only: boolean;
  readonly page_size: number;
  readonly statement_offset: number;
  readonly ledger_offset: number;
}

function usePageIndex(scope: string) {
  const [state, setState] = useState({ scope, index: 0 });
  return {
    index: state.scope === scope ? state.index : 0,
    change: (index: number) => setState({ scope, index }),
  };
}

function pager(name: string, state: ReturnType<typeof usePageIndex>, count: number, size: number) {
  const pages = Math.ceil(count / size);
  if (pages <= 1 && state.index === 0) return null;
  return (
    <Pager
      label={`${name} pages`}
      previousLabel={`Previous ${name} page`}
      nextLabel={`Next ${name} page`}
      page={state.index}
      pageCount={Math.max(state.index + 1, pages)}
      onPageChange={state.change}
      data-print="hide"
    />
  );
}

export function useBankReview(
  period: Period | null,
  filter: LineFilter,
  search: string,
  manual = false,
) {
  const [term, setTerm] = useState(search.trim());
  useEffect(() => {
    const timer = setTimeout(() => setTerm(search.trim()), 250);
    return () => clearTimeout(timer);
  }, [search]);
  const applied = search.trim() ? term : '';
  const statement = usePageIndex(JSON.stringify([period, filter, applied]));
  const ledger = usePageIndex(JSON.stringify([period, manual ? applied : '']));
  const request: ReviewRequest | null = period && {
    ...period,
    statement_filter: filter,
    statement_search: manual ? '' : applied,
    ledger_search: manual ? applied : '',
    open_only: manual,
    page_size: manual ? MANUAL_SIZE : REVIEW_SIZE,
    statement_offset: statement.index * REVIEW_SIZE,
    ledger_offset: ledger.index * (manual ? MANUAL_SIZE : REVIEW_SIZE),
  };
  const recon = useErpResource<BankReconciliation>(
    request ? `fn:getBankReconciliation:${JSON.stringify(request)}` : null,
    (signal) =>
      callErpFunction<BankReconciliation>('getBankReconciliation', { ...request }, signal),
  );
  const page = recon.data?.page;
  const manualPeriod =
    period &&
    page &&
    (page.ledger > page.size ||
      page.unmatched_ledger + (recon.data?.earlier_lines?.length ?? 0) > MANUAL_SIZE)
      ? { from: period.from, to: period.to }
      : undefined;
  return {
    recon,
    manualPeriod,
    request,
    statementPager: page && pager('statement', statement, page.filtered_statements, page.size),
    ledgerPager: page && pager('ledger', ledger, page.filtered_ledger, page.size),
  };
}

const header = ['Date', 'Description', 'Reference', 'Amount', 'Matched journals'];
function rows(lines: readonly BankStatementLine[], decimals: number) {
  return lines.map((l) => [
    l.statement_date.slice(0, 10),
    l.description,
    l.reference,
    l.amount.toFixed(decimals),
    (l.matches ?? []).map((m) => m.journal_number).join(' '),
  ]);
}

export function StatementDownload({
  title,
  filtered,
  lines,
  decimals,
  request,
  page,
  pending,
}: {
  readonly title: string;
  readonly filtered: boolean;
  readonly lines: readonly BankStatementLine[];
  readonly decimals: number;
  readonly request: ReviewRequest;
  readonly page: BankReviewPage | undefined;
  readonly pending: boolean;
}) {
  const toast = useToast();
  const active = useRef<AbortController | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => () => active.current?.abort(), []);
  const downloadAll = async () => {
    if (!page || active.current) return;
    const controller = new AbortController();
    active.current = controller;
    setBusy(true);
    try {
      const parts: BlobPart[] = ['\uFEFF', toCsv(header, [])];
      const seen = new Set<string>();
      for (let offset = 0; offset < page.filtered_statements; offset += page.size) {
        const data = await callErpFunction<BankReconciliation>(
          'getBankReconciliation',
          { ...request, statement_offset: offset },
          controller.signal,
        );
        controller.signal.throwIfAborted();
        const batch = data.statement_lines ?? [];
        for (const row of batch) seen.add(row.id);
        if (
          data.page?.filtered_statements !== page.filtered_statements ||
          batch.length !== Math.min(page.size, page.filtered_statements - offset) ||
          seen.size !== offset + batch.length
        ) {
          throw new Error('The statement changed. Refresh before downloading it again.');
        }
        parts.push(toCsv([], rows(batch, decimals)));
      }
      saveBlob(new Blob(parts, { type: 'text/csv;charset=utf-8' }), csvFileName(title));
    } catch (err) {
      if (!controller.signal.aborted)
        toast.push(
          err instanceof Error ? err.message : 'Could not download the statement.',
          'error',
        );
    } finally {
      active.current = null;
      if (!controller.signal.aborted) setBusy(false);
    }
  };
  const paged = page && page.filtered_statements > page.size;
  return (
    <>
      {paged && (
        <Btn size="sm" loading={busy} disabled={pending} onClick={() => void downloadAll()}>
          {filtered ? 'Filtered CSV' : 'CSV'}
        </Btn>
      )}
      <ReportCsvButton
        title={paged ? `${title} page ${request.statement_offset / request.page_size + 1}` : title}
        label={paged ? 'Page CSV' : filtered ? 'Filtered CSV' : 'CSV'}
        accessibleLabel={
          filtered && !paged ? 'Download filtered statement lines as CSV' : undefined
        }
        header={header}
        rows={() => rows(lines, decimals)}
        disabled={lines.length === 0}
      />
    </>
  );
}
