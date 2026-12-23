import { Link } from 'react-router-dom';
import { Link2Icon, UnlinkIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { DataTableColumn } from '@erp/components/DataTable';
import type { BankLedgerLine, BankStatementLine } from '../lib/bankStatement';
import { financePath, journalPath } from '../lib/links';

/** A journal number linking to the journal's lines. */
function JournalLink({
  journalId,
  number,
}: {
  readonly journalId: string;
  readonly number: string;
}) {
  return (
    <Link
      to={journalPath(journalId)}
      className={cn(
        focusRing,
        'rounded font-mono text-[var(--eh-ink,var(--accent))] hover:underline',
      )}
    >
      {number}
    </Link>
  );
}

function Described({
  description,
  reference,
  tone,
}: {
  readonly description: string;
  readonly reference: string;
  readonly tone: string;
}) {
  return (
    <span className="flex flex-col leading-tight">
      <span className={cn('truncate', tone)}>{description || '—'}</span>
      {reference && (
        <span className={cn(chromeText.tight, 'font-mono text-ink3')}>{reference}</span>
      )}
    </span>
  );
}

function SignedAmount({
  value,
  money,
}: {
  readonly value: number;
  readonly money: (value: number) => string;
}) {
  return <span className={value < 0 ? 'text-bad' : 'text-good'}>{money(value)}</span>;
}

/** A statement line's date, description, and amount (the match column is the screen's own). */
export function statementLineColumns(
  money: (value: number) => string,
): DataTableColumn<BankStatementLine>[] {
  return [
    {
      key: 'date',
      header: 'Date',
      render: (line) => dayMediumLabel(line.statement_date.slice(0, 10)) || '—',
    },
    {
      key: 'description',
      header: 'Description',
      render: (line) => (
        <Described description={line.description} reference={line.reference} tone="text-ink" />
      ),
    },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      render: (line) => <SignedAmount value={line.amount} money={money} />,
    },
  ];
}

/** The posted ledger lines on the bank account, and whether each is on the statement. */
export function ledgerLineColumns(
  money: (value: number) => string,
): DataTableColumn<BankLedgerLine>[] {
  return [
    { key: 'date', header: 'Date', render: (l) => dayMediumLabel(l.date.slice(0, 10)) || '—' },
    {
      key: 'journal',
      header: 'Journal',
      render: (l) => (
        <JournalLink journalId={l.journal_id} number={l.journal_number || 'Journal'} />
      ),
    },
    {
      key: 'description',
      header: 'Description',
      render: (l) => (
        <Described description={l.description} reference={l.reference} tone="text-ink2" />
      ),
    },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      render: (l) => <SignedAmount value={l.amount} money={money} />,
    },
    {
      key: 'state',
      header: 'On the statement',
      render: (l) =>
        l.matched_line_id ? (
          <Chip tone="good" icon={null}>
            Matched
          </Chip>
        ) : (
          <Chip tone="warn" icon={null}>
            Not yet
          </Chip>
        ),
    },
  ];
}

/**
 * A statement line's match: the ledger line it is matched to (and an unmatch),
 * or the unmatched ledger lines of its amount to pick from, the server's
 * suggestion first.
 */
export function MatchCell({
  line,
  matched,
  candidates,
  suggested,
  picked,
  pending,
  canWrite,
  money,
  onPick,
  onMatch,
  onUnmatch,
}: {
  readonly line: BankStatementLine;
  /** The ledger line it is matched to, when it is and that line is on screen. */
  readonly matched: BankLedgerLine | undefined;
  readonly candidates: readonly BankLedgerLine[];
  readonly suggested: string | undefined;
  readonly picked: string;
  readonly pending: boolean;
  readonly canWrite: boolean;
  readonly money: (value: number) => string;
  readonly onPick: (ledgerId: string) => void;
  readonly onMatch: (ledgerId: string) => void;
  readonly onUnmatch: () => void;
}) {
  if (line.ledger_id) {
    return (
      <span className="inline-flex flex-wrap items-center gap-1.5">
        <Chip tone="good" icon={null}>
          Matched
        </Chip>
        {matched && <JournalLink journalId={matched.journal_id} number={matched.journal_number} />}
        {canWrite && (
          <Btn
            size="xs"
            variant="quiet"
            icon={<UnlinkIcon className="size-3" />}
            loading={pending}
            data-print="hide"
            onClick={onUnmatch}
            aria-label={`Unmatch the statement line of ${money(line.amount)}`}
          >
            Unmatch
          </Btn>
        )}
      </span>
    );
  }
  if (candidates.length === 0) {
    return (
      <span className={cn(chromeText.xs, 'inline-flex flex-wrap items-center gap-1.5 text-ink3')}>
        No unmatched ledger line of this amount
        {canWrite && (
          <Link
            to={financePath('journal-entry')}
            data-print="hide"
            className={cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline')}
          >
            Post a journal
          </Link>
        )}
      </span>
    );
  }
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5" data-print="hide">
      {suggested && (
        <Chip tone="accent" icon={null}>
          Suggested
        </Chip>
      )}
      <select
        aria-label="Ledger line to match"
        className={cn(INPUT_CLS, 'erp-select w-auto max-w-56 py-0.5')}
        value={picked}
        disabled={!canWrite || pending}
        onChange={(e) => onPick(e.target.value)}
      >
        {candidates.map((c) => (
          <option key={c.ledger_id} value={c.ledger_id}>
            {c.journal_number} · {dayMediumLabel(c.date.slice(0, 10))}
            {c.reference ? ` · ${c.reference}` : ''}
          </option>
        ))}
      </select>
      {canWrite && (
        <Btn
          size="xs"
          variant={suggested ? 'primary' : 'quiet'}
          icon={<Link2Icon className="size-3" />}
          disabled={!picked}
          loading={pending}
          onClick={() => onMatch(picked)}
        >
          {pending ? 'Matching…' : 'Match'}
        </Btn>
      )}
    </span>
  );
}
