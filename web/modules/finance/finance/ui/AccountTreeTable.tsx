import { Link } from 'react-router-dom';
import { BookOpenTextIcon, ChevronDownIcon, ChevronRightIcon, PencilIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import type { TreeRow } from '../lib/accountTree';
import { accountLedgerPath, recordPath } from '../lib/links';
import { yearStart } from '../lib/periods';
import { CELL, HEAD_CELL, NUM_HEAD } from './ReportParts';

const ICON_LINK = cn(
  focusRing,
  'grid size-6 place-items-center rounded text-ink3 hover:bg-panel hover:text-[var(--eh-ink)]',
);

function Chevron({ expanded }: { readonly expanded: boolean }) {
  const Icon = expanded ? ChevronDownIcon : ChevronRightIcon;
  return <Icon aria-hidden="true" className={cn('size-3.5', !expanded && 'rtl:-scale-x-100')} />;
}

/**
 * The chart of accounts as a tree grid: a heading row per account type, then
 * each account indented under its parent with its balance and the total of
 * the accounts beneath it, and links to its ledger and record.
 */
export function AccountTreeTable({
  rows,
  asOf,
  balancesKnown,
  canToggle,
  subtypeLabel,
  money,
  onToggle,
}: {
  readonly rows: readonly TreeRow[];
  /** The day the balances are as of; ledgers open from its year start. */
  readonly asOf: string;
  readonly balancesKnown: boolean;
  /** Branches fold only while no search narrows the tree. */
  readonly canToggle: boolean;
  readonly subtypeLabel: (subtype: string) => string;
  readonly money: (value: number) => string;
  readonly onToggle: (key: string) => void;
}) {
  return (
    <div className="overflow-x-auto">
      <table role="treegrid" aria-label="Chart of accounts" className="w-full min-w-[40rem]">
        <thead>
          <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
            <th scope="col" className={HEAD_CELL}>
              Account
            </th>
            <th scope="col" className={HEAD_CELL}>
              Subtype
            </th>
            <th scope="col" className={NUM_HEAD}>
              Balance
            </th>
            <th scope="col" className={NUM_HEAD}>
              With sub-accounts
            </th>
            <th scope="col" className={cn(HEAD_CELL, 'w-20')}>
              <span className="sr-only">Actions</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) =>
            row.kind === 'group' ? (
              <tr
                key={`group-${row.group.type}`}
                aria-level={1}
                aria-expanded={row.expanded}
                className="border-b border-edge bg-[var(--eh-soft,var(--panel2))]"
              >
                <th scope="rowgroup" colSpan={3} className={cn(CELL, 'text-start')}>
                  <button
                    tabIndex={!canToggle ? -1 : 0}
                    type="button"
                    onClick={() => onToggle(`type:${row.group.type}`)}
                    disabled={!canToggle}
                    className={cn(
                      focusRing,
                      chromeText.sm,
                      'flex items-center gap-1.5 rounded px-1 font-semibold text-ink',
                    )}
                  >
                    <Chevron expanded={row.expanded} />
                    {row.group.label}
                    <span className={cn(chromeText.xs, 'font-normal text-ink3')}>
                      {formatCount(row.group.count)}
                    </span>
                  </button>
                </th>
                <td className={cn(CELL, chromeText.sm, 'erp-num font-semibold')}>
                  {balancesKnown ? money(row.group.total) : '—'}
                </td>
                <td />
              </tr>
            ) : (
              <tr
                key={row.node.id}
                aria-level={row.depth + 2}
                aria-expanded={row.node.children.length > 0 ? row.expanded : undefined}
                className={cn(
                  'border-b border-edge last:border-0 hover:bg-panel2',
                  !row.node.active && 'opacity-60',
                )}
              >
                <td
                  className={cn(CELL, 'pe-2')}
                  style={{ paddingInlineStart: `${0.75 + row.depth * 1.1}rem` }}
                >
                  <span className="flex min-w-0 items-center gap-1.5">
                    {row.node.children.length > 0 ? (
                      <button
                        tabIndex={!canToggle ? -1 : 0}
                        type="button"
                        aria-label={`${row.expanded ? 'Collapse' : 'Expand'} ${row.node.name}`}
                        onClick={() => onToggle(row.node.id)}
                        disabled={!canToggle}
                        className={cn(
                          focusRing,
                          'grid size-5 place-items-center rounded text-ink3 hover:text-ink',
                        )}
                      >
                        <Chevron expanded={row.expanded} />
                      </button>
                    ) : (
                      <span aria-hidden="true" className="size-5" />
                    )}
                    <span className={cn(chromeText.xs, 'shrink-0 font-mono text-ink3')}>
                      {row.node.code}
                    </span>
                    <Link
                      to={accountLedgerPath(row.node.id, yearStart(asOf), asOf)}
                      className={cn(
                        focusRing,
                        chromeText.sm,
                        'min-w-0 truncate rounded hover:underline',
                        row.context ? 'text-ink3' : 'text-ink',
                      )}
                    >
                      {row.node.name}
                    </Link>
                    {!row.node.active && <Chip tone="muted">Inactive</Chip>}
                    {row.node.system && (
                      <span className={cn(chromeText.tight, 'text-ink3')}>System</span>
                    )}
                  </span>
                </td>
                <td className={cn(CELL, chromeText.xs, 'text-ink3')}>
                  {subtypeLabel(row.node.subtype)}
                </td>
                <td className={cn(CELL, chromeText.sm, 'erp-num text-ink2')}>
                  {balancesKnown ? money(row.node.balance) : '—'}
                </td>
                <td className={cn(CELL, chromeText.sm, 'erp-num font-medium text-ink')}>
                  {balancesKnown && row.node.children.length > 0 ? money(row.node.total) : ''}
                </td>
                <td className={CELL}>
                  <span className="flex justify-end gap-1">
                    <Link
                      to={accountLedgerPath(row.node.id, yearStart(asOf), asOf)}
                      aria-label={`Ledger of ${row.node.name}`}
                      title="Ledger"
                      className={ICON_LINK}
                    >
                      <BookOpenTextIcon aria-hidden="true" className="size-3.5" />
                    </Link>
                    <Link
                      to={recordPath('finance', 'accounts', row.node.id)}
                      aria-label={`Open ${row.node.name}`}
                      title="Open"
                      className={ICON_LINK}
                    >
                      <PencilIcon aria-hidden="true" className="size-3.5" />
                    </Link>
                  </span>
                </td>
              </tr>
            ),
          )}
        </tbody>
      </table>
    </div>
  );
}
