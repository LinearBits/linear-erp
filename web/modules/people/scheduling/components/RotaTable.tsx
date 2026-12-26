import { useMemo } from 'react';
import { UsersIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel, dayWeekdayLabel } from '@erp/kit/days';
import { fieldTone, formatFieldValue, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { TONE_RULE } from '@erp/components/ToneDot';
import { hoursLabel, sortRota, type DayCover, type RotaOrder, type RotaRow } from '../lib/rota';
import { shiftSpan, STATUS_FIELD, statusOf } from '../lib/rotaView';

const ORDER_IDS: readonly RotaOrder[] = ['name', 'hours'];
const ORDERS: readonly { readonly value: RotaOrder; readonly label: string }[] = [
  { value: 'name', label: 'Name' },
  { value: 'hours', label: 'Hours' },
];

const HEAD_CELL = cn(chromeText.xs, 'border-b border-edge px-2 py-2 font-medium');
const STICKY = 'sticky start-0 z-[1]';

function ShiftCard({
  shift,
  clash,
  showRole,
  onOpen,
}: {
  readonly shift: ErpRecord;
  readonly clash: boolean;
  readonly showRole: boolean;
  readonly onOpen: (id: string) => void;
}) {
  const tone = fieldTone(STATUS_FIELD, shift) ?? 'neutral';
  const role = typeof shift['role'] === 'string' ? shift['role'] : '';
  const span = shiftSpan(shift);
  return (
    <button
      tabIndex={0}
      type="button"
      onClick={() => {
        if (typeof shift.id === 'string') onOpen(shift.id);
      }}
      aria-label={`${span}${role ? `, ${role}` : ''}, ${formatFieldValue(STATUS_FIELD, shift)}${clash ? ', overlaps another shift' : ''}`}
      className={cn(
        focusRing,
        TONE_RULE[tone],
        chromeText.xs,
        'flex min-h-8 w-full flex-col justify-center rounded-[calc(var(--radius)-2px)] border border-s-[3px] border-edge bg-[var(--eh-soft,var(--panel2))] px-1.5 py-1 text-start hover:border-[var(--eh-line,var(--border-strong))]',
        clash && 'ring-1 ring-bad',
        statusOf(shift) === 'cancelled' && 'line-through opacity-60',
      )}
    >
      <span className="font-medium text-ink tabular-nums">{span}</span>
      {showRole && role && <span className="truncate text-ink3">{role}</span>}
    </button>
  );
}

/**
 * The week as a grid: one row per employee, one column per day, each shift a
 * card that opens its quick actions. The viewer orders the people by name or
 * hours and can hide the roles; both choices are kept per screen.
 */
export function RotaTable({
  rows,
  days,
  today,
  cover,
  overlaps,
  names,
  onOpen,
}: {
  readonly rows: readonly RotaRow[];
  readonly days: readonly string[];
  readonly today: string;
  readonly cover: readonly DayCover[];
  readonly overlaps: ReadonlySet<string>;
  /** Employee names by id, as far as they have resolved. */
  readonly names: ReadonlyMap<string, string>;
  readonly onOpen: (shiftId: string) => void;
}) {
  const [showRoles, setShowRoles] = useScreenPref<boolean>('shift-roles', true);
  const [order, setOrder] = useScreenPref<RotaOrder>('rota-order', 'name', { allowed: ORDER_IDS });
  const sorted = useMemo(
    () => sortRota(rows, (id) => names.get(id) ?? id, order),
    [rows, names, order],
  );
  return (
    <ErpSection
      title="Shifts per employee"
      icon={UsersIcon}
      landmark
      count={rows.length}
      resetKeys={[rows, days]}
      description="Select a shift for its steps. Shifts that clash for one person are ringed."
      actions={
        <>
          <Segments label="Order people by" options={ORDERS} value={order} onChange={setOrder} />
          <ErpSwitch label="Roles" checked={showRoles} onChange={setShowRoles} />
        </>
      }
    >
      <div className="erp-rota overflow-x-auto rounded-b-[var(--radius)]">
        <table className={cn(chromeText.sm, 'w-full min-w-[56rem] border-collapse text-start')}>
          <caption className="sr-only">Shifts per employee per day</caption>
          <thead className="bg-panel2">
            <tr>
              <th scope="col" className={cn(HEAD_CELL, STICKY, 'w-44 bg-panel2 text-ink3')}>
                Employee
              </th>
              {days.map((day) => (
                <th
                  key={day}
                  scope="col"
                  aria-current={day === today ? 'date' : undefined}
                  className={cn(
                    HEAD_CELL,
                    'border-s',
                    day === today ? 'text-[var(--eh-ink,var(--accent))]' : 'text-ink3',
                  )}
                >
                  <time dateTime={day} title={dayLongLabel(day)}>
                    {dayWeekdayLabel(day)}
                  </time>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {sorted.map((row) => (
              <tr key={row.employeeId} className="align-top">
                <th
                  scope="row"
                  className={cn(
                    STICKY,
                    'border-b border-edge bg-panel px-2 py-1.5 text-start font-normal',
                  )}
                >
                  <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                    {names.get(row.employeeId) ?? 'Employee'}
                  </span>
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {`${hoursLabel(row.hours)} · ${countOf(row.shifts, 'shift')}`}
                  </span>
                </th>
                {days.map((day) => (
                  <td key={day} className="border-b border-s border-edge p-1">
                    <ul className="m-0 flex list-none flex-col gap-1 p-0">
                      {(row.days.get(day) ?? []).map((shift) => (
                        <li key={String(shift.id)}>
                          <ShiftCard
                            shift={shift}
                            clash={overlaps.has(String(shift.id))}
                            showRole={showRoles}
                            onOpen={onOpen}
                          />
                        </li>
                      ))}
                    </ul>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
          <tfoot className="bg-panel2">
            <tr>
              <th
                scope="row"
                className={cn(
                  chromeText.xs,
                  STICKY,
                  'bg-panel2 px-2 py-1.5 text-start font-medium text-ink3',
                )}
              >
                On shift
              </th>
              {cover.map((c) => (
                <td
                  key={c.day}
                  className={cn(
                    chromeText.xs,
                    'border-s border-edge px-2 py-1.5 text-ink2 tabular-nums',
                  )}
                >
                  {c.people ? `${formatCount(c.people)} · ${hoursLabel(c.hours)}` : '—'}
                </td>
              ))}
            </tr>
          </tfoot>
        </table>
      </div>
    </ErpSection>
  );
}
