import { useEffect, useMemo, useRef, useState } from 'react';
import { CalculatorIcon, UserPlusIcon, XIcon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  TextInput,
} from '@linearbits/sdk/ui';
import { isIsoDay } from '@erp/kit/days';
import { formatPercent, formatQuantity } from '@erp/kit/format';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  decimalMark,
  POOL_CSV_HEADER,
  poolCsvRows,
  poolShares,
  poolTotals,
  typedNumber,
  type Owed,
  type PoolBasis,
  type PoolMember,
  type PoolShare,
} from '../lib/pool';

interface Member {
  readonly id: string;
  readonly hours: string;
  readonly points: string;
}

const BASES: readonly { readonly value: PoolBasis; readonly label: string }[] = [
  { value: 'hours', label: 'Hours' },
  { value: 'points', label: 'Points' },
  { value: 'equal', label: 'Equally' },
];

/** Empty, or a number that is not below zero. */
const isAmount = (typed: string) =>
  typed.trim() === '' || (typedNumber(typed, decimalMark()) ?? -1) >= 0;

const CELL_Y = 'py-[var(--erp-cell-y,0.4rem)]';
const HEAD = cn(CELL_Y, 'erp-num ps-2 font-medium');

/**
 * The pool calculator's working state. It lives with the page, so switching to
 * the payout view and back keeps the roster and its hours or points.
 */
export function useTipPool(owed: readonly Owed[], totalOwed: number, decimals: number) {
  const [edited, setEdited] = useState<readonly Member[] | null>(null);
  const [basis, setBasis] = useState<PoolBasis>('hours');
  const [poolText, setPoolText] = useState('');
  const [adding, setAdding] = useState('');
  const ownById = useMemo(() => new Map(owed.map((o) => [o.employeeId, o.total])), [owed]);
  const decimal = decimalMark();
  // The pool starts as everyone owed tips in the window; add or remove people freely.
  const roster = useMemo<readonly Member[]>(
    () => edited ?? owed.map((o) => ({ id: o.employeeId, hours: '', points: '' })),
    [edited, owed],
  );
  const members = useMemo<readonly PoolMember[]>(
    () =>
      roster.map((m) => ({
        id: m.id,
        hours: typedNumber(m.hours, decimal) || 0,
        points: typedNumber(m.points, decimal) || 0,
        own: ownById.get(m.id) ?? 0,
      })),
    [roster, ownById, decimal],
  );
  const poolTotal =
    poolText.trim() === '' ? totalOwed : Math.max(0, typedNumber(poolText, decimal) || 0);
  const shares = useMemo(
    () => poolShares(poolTotal, members, basis, decimals),
    [poolTotal, members, basis, decimals],
  );
  const totals = useMemo(() => poolTotals(shares, members, decimals), [shares, members, decimals]);
  return {
    roster,
    members,
    shares,
    totals,
    basis,
    setBasis,
    poolText,
    setPoolText,
    adding,
    setAdding,
    ownOf: (id: string) => ownById.get(id) ?? 0,
    edit: (id: string, patch: Partial<Member>) =>
      setEdited(roster.map((m) => (m.id === id ? { ...m, ...patch } : m))),
    remove: (id: string) => setEdited(roster.filter((m) => m.id !== id)),
    add: () => {
      setEdited([...roster, { id: adding, hours: '', points: '' }]);
      setAdding('');
    },
  };
}

type TipPool = ReturnType<typeof useTipPool>;

const moveTone = (difference: number) =>
  difference > 0 ? 'text-good' : difference < 0 ? 'text-warn' : 'text-ink3';

const signed = (difference: number, money: (n: number) => string) =>
  `${difference > 0 ? '+' : ''}${money(difference)}`;

/**
 * A planning sheet that shares a period's tips by hours, points, or equally,
 * and shows what that would move between people. It books nothing.
 */
export function PoolCalculator({
  pool,
  names,
  money,
  totalOwed,
  upTo,
  onUpTo,
}: {
  readonly pool: TipPool;
  readonly names: ReadonlyMap<string, string>;
  readonly money: (n: number) => string;
  readonly totalOwed: number;
  readonly upTo: string;
  readonly onUpTo: (day: string) => void;
}) {
  const [compare, setCompare] = useScreenPref<boolean>('pool:compare', true);
  const { roster, shares, basis, totals } = pool;
  const weighted = basis !== 'equal';
  const weightMissing = weighted && shares.every((s) => s.weight === 0);
  const tableRef = useRef<HTMLTableElement>(null);
  const pickerRef = useRef<HTMLInputElement>(null);
  const focusAdded = useRef(false);
  useFocusRescue(tableRef, { control: '[data-pool-remove]', fallback: pickerRef });

  useEffect(() => {
    if (!focusAdded.current) return;
    focusAdded.current = false;
    const weights = tableRef.current?.querySelectorAll<HTMLElement>('[data-pool-weight]');
    ((weighted ? [...(weights ?? [])].at(-1) : undefined) ?? pickerRef.current)?.focus();
  }, [roster, weighted]);

  const remove = (id: string) => {
    pool.remove(id);
    announce(`${names.get(id) ?? 'Employee'} taken out of the pool.`);
  };
  const add = () => {
    focusAdded.current = true;
    const name = names.get(pool.adding);
    pool.add();
    announce(name ? `${name} added to the pool.` : 'Added to the pool.');
  };

  return (
    <ErpSection
      title="Pool calculator"
      icon={CalculatorIcon}
      count={roster.length}
      landmark
      padded
      resetKeys={[upTo, basis]}
      description="A planning sheet: it shows how a pool would be shared. Checkout books each tip to the cashier who took it, and a payout pays each person their own tips."
    >
      <ErpStack tight>
        <ErpToolbar
          label="Pool settings"
          align="end"
          start={
            <>
              <Field
                label="Pool"
                hint={`Empty uses what is owed: ${money(totalOwed)}.`}
                error={
                  isAmount(pool.poolText) ? undefined : 'Enter an amount. It counts as 0 for now.'
                }
                className="w-44"
              >
                <TextInput
                  inputMode="decimal"
                  value={pool.poolText}
                  placeholder={String(totalOwed)}
                  onChange={(e) => pool.setPoolText(e.target.value)}
                />
              </Field>
              <Field label="Tips up to" className="w-44">
                <TextInput type="date" value={upTo} onChange={(e) => onUpTo(e.target.value)} />
              </Field>
              <Segments<PoolBasis>
                label="Share by"
                value={basis}
                onChange={pool.setBasis}
                options={BASES}
              />
            </>
          }
          end={
            <>
              <LogicFlowButton
                target={{ kind: 'rule', id: 'tips.guard_policy', title: 'Tips guard policy' }}
              >
                Tip policy flow
              </LogicFlowButton>
              <ErpSwitch label="Compare with own tips" checked={compare} onChange={setCompare} />
              <ReportCsvButton
                title={`Tip pool ${upTo}`}
                fileName={isIsoDay(upTo) ? `tip-pool-${upTo}.csv` : undefined}
                disabled={shares.length === 0}
                header={POOL_CSV_HEADER}
                rows={() => poolCsvRows(shares, pool.members, (id) => names.get(id) ?? id)}
              />
            </>
          }
        />
        {weightMissing && (
          <p role="status" className={cn(chromeText.sm, 'text-warn')}>
            Enter {basis === 'hours' ? 'the hours each person worked' : 'each person’s points'} to
            share the pool.
          </p>
        )}
        {roster.length === 0 ? (
          <EmptyState
            className="py-6"
            icon={<CalculatorIcon />}
            title="Nobody is in the pool"
            hint="Add the people who share it."
          />
        ) : (
          <div className="overflow-x-auto">
            <table
              ref={tableRef}
              aria-label="Pool shares"
              className={cn(chromeText.sm, 'w-full border-collapse')}
            >
              <thead>
                <tr className="text-ink3">
                  <th scope="col" className={cn(CELL_Y, 'pe-2 text-start font-medium')}>
                    Employee
                  </th>
                  {weighted && (
                    <th scope="col" className={cn(CELL_Y, 'erp-num w-24 pe-2 font-medium')}>
                      {basis === 'hours' ? 'Hours' : 'Points'}
                    </th>
                  )}
                  <th scope="col" className={HEAD}>
                    Share
                  </th>
                  {compare && (
                    <>
                      <th scope="col" className={HEAD}>
                        Own tips
                      </th>
                      <th scope="col" className={HEAD}>
                        Moves
                      </th>
                    </>
                  )}
                  <th scope="col" className="w-8" data-print="hide">
                    <span className="sr-only">Remove</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {shares.map((s, i) => {
                  const member = roster[i];
                  if (!member) return null;
                  return (
                    <PoolRow
                      key={s.id}
                      share={s}
                      member={member}
                      name={names.get(s.id)}
                      basis={basis}
                      own={pool.ownOf(s.id)}
                      compare={compare}
                      money={money}
                      onEdit={(patch) => pool.edit(member.id, patch)}
                      onRemove={() => remove(member.id)}
                    />
                  );
                })}
              </tbody>
              <tfoot>
                <tr className="border-t border-edge2 font-semibold text-ink">
                  <th scope="row" className={cn(CELL_Y, 'pe-2 text-start font-semibold')}>
                    Total
                  </th>
                  {weighted && (
                    <td className={cn(CELL_Y, 'erp-num pe-2')}>{formatQuantity(totals.weight)}</td>
                  )}
                  <td className={cn(CELL_Y, 'erp-num ps-2')}>{money(totals.share)}</td>
                  {compare && (
                    <>
                      <td className={cn(CELL_Y, 'erp-num ps-2')}>{money(totals.own)}</td>
                      <td className={cn(CELL_Y, 'erp-num ps-2', moveTone(totals.difference))}>
                        {signed(totals.difference, money)}
                      </td>
                    </>
                  )}
                  <td data-print="hide" />
                </tr>
              </tfoot>
            </table>
          </div>
        )}
        <div data-print="hide" className="flex items-end gap-[var(--erp-gap,0.5rem)]">
          <Field label="Add to the pool" className="min-w-0 flex-1">
            <RefPicker
              entity="Employee"
              name="pool_employee"
              label="Add to the pool"
              value={pool.adding}
              onChange={pool.setAdding}
              inputRef={pickerRef}
            />
          </Field>
          <Btn
            variant="ghost"
            icon={<UserPlusIcon className="size-3.5" />}
            disabled={!pool.adding || roster.some((m) => m.id === pool.adding)}
            onClick={add}
          >
            Add
          </Btn>
        </div>
      </ErpStack>
    </ErpSection>
  );
}

function PoolRow({
  share,
  member,
  name,
  basis,
  own,
  compare,
  money,
  onEdit,
  onRemove,
}: {
  readonly share: PoolShare;
  readonly member: Member;
  readonly name: string | undefined;
  readonly basis: PoolBasis;
  readonly own: number;
  readonly compare: boolean;
  readonly money: (n: number) => string;
  readonly onEdit: (patch: Partial<Member>) => void;
  readonly onRemove: () => void;
}) {
  return (
    <tr data-row-key={share.id} className="border-t border-edge">
      <th scope="row" className={cn(CELL_Y, 'pe-2 text-start font-normal text-ink')}>
        {name ?? 'Employee'}
      </th>
      {basis !== 'equal' && (
        <td className={cn(CELL_Y, 'pe-2 text-end')}>
          <input
            data-pool-weight
            aria-label={`${basis === 'hours' ? 'Hours' : 'Points'} for ${name ?? 'employee'}`}
            inputMode="decimal"
            className={cn(INPUT_CLS, 'w-20 text-end tabular-nums')}
            aria-invalid={!isAmount(basis === 'hours' ? member.hours : member.points) || undefined}
            value={basis === 'hours' ? member.hours : member.points}
            onChange={(e) =>
              onEdit(basis === 'hours' ? { hours: e.target.value } : { points: e.target.value })
            }
          />
        </td>
      )}
      <td className={cn(CELL_Y, 'erp-num ps-2 font-medium text-ink')}>
        {money(share.share)}
        <span className={cn(chromeText.xs, 'block text-ink3')}>{formatPercent(share.percent)}</span>
      </td>
      {compare && (
        <>
          <td className={cn(CELL_Y, 'erp-num ps-2 text-ink2')}>{money(own)}</td>
          <td className={cn(CELL_Y, 'erp-num ps-2', moveTone(share.difference))}>
            {signed(share.difference, money)}
          </td>
        </>
      )}
      <td className={cn(CELL_Y, 'text-end')} data-print="hide">
        <Btn
          data-pool-remove
          size="xs"
          variant="quiet"
          aria-label={`Take ${name ?? 'employee'} out of the pool`}
          icon={<XIcon className="size-3" />}
          onClick={onRemove}
        />
      </td>
    </tr>
  );
}
