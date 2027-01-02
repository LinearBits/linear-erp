import { useState } from 'react';
import { Link } from 'react-router-dom';
import { BookCheckIcon, Link2Icon, ListPlusIcon, UnlinkIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { DataTableColumn } from '@erp/components/DataTable';
import type { BankLedgerLine, BankRuleMatch, BankStatementLine } from '../lib/bankStatement';
import { journalPath } from '../lib/links';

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
        ) : l.offset ? (
          <Chip tone="muted" icon={null}>
            Cancelled out
          </Chip>
        ) : (
          <Chip tone="warn" icon={null}>
            Not yet
          </Chip>
        ),
    },
  ];
}

/** The journals a statement line is matched to: two by number, the rest counted. */
function MatchedJournals({ line }: { readonly line: BankStatementLine }) {
  const matches = line.matches ?? [];
  return (
    <>
      {matches.slice(0, 2).map((m) => (
        <span key={m.ledger_id} className="inline-flex items-center gap-1">
          <JournalLink journalId={m.journal_id} number={m.journal_number || 'Journal'} />
          {m.difference && (
            <span className={cn(chromeText.tight, 'text-ink3')}>posted with the match</span>
          )}
        </span>
      ))}
      {matches.length > 2 && (
        <span className={cn(chromeText.xs, 'text-ink3')}>and {matches.length - 2} more</span>
      )}
    </>
  );
}

/**
 * A statement line's match: the ledger lines it is matched to (and an
 * unmatch), or the unmatched ledger lines of its amount to pick from, the
 * server's suggestion first, and a way to match it to several or post it.
 */
export function MatchCell({
  line,
  candidates,
  partialLedger,
  suggested,
  picked,
  rule,
  pending,
  signedOff,
  canWrite,
  money,
  onPick,
  onMatch,
  onPostByRule,
  onMore,
  onUnmatch,
}: {
  readonly line: BankStatementLine;
  readonly candidates: readonly BankLedgerLine[];
  readonly partialLedger: boolean;
  readonly suggested: string | undefined;
  readonly picked: string;
  /** The bank rule that says which account the line is posted to. */
  readonly rule: BankRuleMatch | undefined;
  readonly pending: boolean;
  /** Its statement is signed off, so its match cannot change. */
  readonly signedOff: boolean;
  readonly canWrite: boolean;
  readonly money: (value: number) => string;
  readonly onPick: (ledgerId: string) => void;
  readonly onMatch: (ledgerId: string) => void;
  readonly onPostByRule: (rule: BankRuleMatch) => void;
  /** Opens the sheet that matches several lines, posts a fee, or books a payout. */
  readonly onMore: () => void;
  readonly onUnmatch: () => void;
}) {
  if (line.ledger_id) {
    return (
      <span className="inline-flex flex-wrap items-center gap-1.5">
        <Chip tone="good" icon={null}>
          {signedOff ? 'Signed off' : 'Matched'}
        </Chip>
        <MatchedJournals line={line} />
        {canWrite && !signedOff && (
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
  if (signedOff) {
    return (
      <span className={cn(chromeText.xs, 'text-ink3')}>Before the first signed-off statement</span>
    );
  }
  const more = (label: string) => (
    <Btn
      size="xs"
      variant="quiet"
      icon={<ListPlusIcon className="size-3" />}
      disabled={pending}
      data-print="hide"
      onClick={onMore}
      aria-label={`${label}: ${line.description || 'statement line'} of ${money(line.amount)}`}
    >
      {label}
    </Btn>
  );
  if (rule) {
    return (
      <span className="inline-flex flex-wrap items-center gap-1.5">
        <Chip tone="accent" icon={null}>
          Rule
        </Chip>
        <span className={cn(chromeText.xs, 'text-ink2')}>
          {rule.rule_name}, to {rule.account_label}
        </span>
        {canWrite && (
          <>
            <Btn
              size="xs"
              variant="primary"
              icon={<BookCheckIcon className="size-3" />}
              loading={pending}
              data-print="hide"
              onClick={() => onPostByRule(rule)}
              aria-label={`Post ${money(line.amount)} to ${rule.account_label}`}
            >
              {pending ? 'Posting…' : 'Post'}
            </Btn>
            {more('Other')}
          </>
        )}
      </span>
    );
  }
  if (candidates.length === 0) {
    return (
      <span className={cn(chromeText.xs, 'inline-flex flex-wrap items-center gap-1.5 text-ink3')}>
        {partialLedger
          ? 'No match on this page. Search all ledger lines.'
          : 'No unmatched ledger line of this amount'}
        {canWrite && more('Match or post')}
      </span>
    );
  }
  // Another statement may have taken a previous pick or suggestion since the last read.
  const suggestion = suggested && candidates.find((line) => line.ledger_id === suggested);
  const selected =
    (picked && candidates.find((line) => line.ledger_id === picked)) ||
    suggestion ||
    candidates[0]!;
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5" data-print="hide">
      {suggestion && (
        <Chip tone="accent" icon={null}>
          Suggested
        </Chip>
      )}
      <LedgerSelect
        candidates={candidates}
        selected={selected}
        disabled={!canWrite || pending}
        onPick={onPick}
      />
      {canWrite && (
        <>
          <Btn
            size="xs"
            variant={suggestion ? 'primary' : 'quiet'}
            icon={<Link2Icon className="size-3" />}
            loading={pending}
            onClick={() => onMatch(selected.ledger_id)}
          >
            {pending ? 'Matching…' : 'Match'}
          </Btn>
          {more('Other')}
        </>
      )}
    </span>
  );
}

function LedgerSelect({
  candidates,
  selected,
  disabled,
  onPick,
}: {
  readonly candidates: readonly BankLedgerLine[];
  readonly selected: BankLedgerLine;
  readonly disabled: boolean;
  readonly onPick: (id: string) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  // Common amounts can have thousands of options for every statement row.
  const shown = !expanded && candidates.length > 50 ? [selected] : candidates;
  return (
    <select
      aria-label="Ledger line to match"
      className={cn(INPUT_CLS, 'erp-select w-auto max-w-56 py-0.5')}
      value={selected.ledger_id}
      disabled={disabled}
      onFocus={() => setExpanded(true)}
      onPointerDown={() => setExpanded(true)}
      onBlur={() => setExpanded(false)}
      onChange={(e) => onPick(e.target.value)}
    >
      {shown.map((c) => (
        <option key={c.ledger_id} value={c.ledger_id}>
          {c.journal_number} · {dayMediumLabel(c.date.slice(0, 10))}
          {c.reference ? ` · ${c.reference}` : ''}
        </option>
      ))}
    </select>
  );
}
