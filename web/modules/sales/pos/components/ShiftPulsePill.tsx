import { useState } from 'react';
import {
  ActivityIcon,
  AlertTriangleIcon,
  ArrowUpFromLineIcon,
  CheckIcon,
  ClockIcon,
  FileSpreadsheetIcon,
  SlidersHorizontalIcon,
  VaultIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { currencyDecimals, parseAmount } from '../lib/checkout';
import { shiftLength } from '../lib/liveTills';
import { fetchTillSummary } from '../lib/posApi';

/**
 * Live Shift Pulse pill for the Register Bar + Drawer Cash-Limit Guard Dialog.
 * Displays real-time shift sales/tx count and alerts the cashier when cash in
 * drawer exceeds the register's configured `safe_drop_threshold`, offering a
 * 1-click Safe Drop action and inline manager threshold setting.
 */
export function ShiftPulsePill({
  session,
  currency,
  safeDropThreshold,
  canEditThreshold = false,
  onSaveThreshold,
  onSafeDrop,
  onShiftReport,
}: {
  readonly session: ErpRecord;
  readonly currency: string | undefined;
  readonly safeDropThreshold: number;
  readonly canEditThreshold?: boolean | undefined;
  readonly onSaveThreshold?: ((amount: number) => Promise<boolean>) | undefined;
  readonly onSafeDrop?: (() => void) | null | undefined;
  readonly onShiftReport: () => void;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [editingLimit, setEditingLimit] = useState(false);
  const [limitDraft, setLimitDraft] = useState('');
  const [savingLimit, setSavingLimit] = useState(false);
  const sessionId = String(session.id ?? '');
  const summary = useErpResource(sessionId ? `pos:shift-pulse:${sessionId}` : null, (signal) =>
    fetchTillSummary(sessionId, signal),
  );
  const money = (n: number | null | undefined) =>
    n === null || n === undefined ? '—' : formatMoney(n, currency);
  const expectedCash = summary.data?.expectedCash ?? null;
  const totalSales = summary.data?.totalSales ?? Number(session['total_sales']) ?? 0;
  const txCount = summary.data?.transactions ?? Number(session['total_transactions']) ?? 0;
  const avgBasket = txCount > 0 && totalSales !== null ? totalSales / txCount : 0;
  const overLimit =
    safeDropThreshold > 0 && expectedCash !== null && expectedCash >= safeDropThreshold;
  const nearLimit =
    !overLimit &&
    safeDropThreshold > 0 &&
    expectedCash !== null &&
    expectedCash >= safeDropThreshold * 0.8;
  const ratio =
    safeDropThreshold > 0 && expectedCash !== null
      ? Math.min(100, Math.round((expectedCash / safeDropThreshold) * 100))
      : 0;
  const decimals = currencyDecimals(currency);

  const saveLimit = async () => {
    if (!onSaveThreshold) return;
    const parsed = limitDraft.trim() === '' ? 0 : parseAmount(limitDraft, decimals);
    if (parsed === null || parsed < 0) {
      toast.push('Enter a valid non-negative cash threshold.', 'warn');
      return;
    }
    setSavingLimit(true);
    const ok = await onSaveThreshold(parsed);
    setSavingLimit(false);
    if (ok) {
      toast.push(
        parsed > 0 ? `Safe drop alert set to ${money(parsed)}` : 'Safe drop alert disabled',
        'success',
      );
      setEditingLimit(false);
    } else {
      toast.push('Only a manager or admin can update the drawer threshold.', 'warn');
    }
  };

  return (
    <>
      <button
        tabIndex={0}
        type="button"
        onClick={() => {
          summary.reload();
          setEditingLimit(false);
          setLimitDraft('');
          setOpen(true);
        }}
        title={
          overLimit
            ? `Drawer cash (${money(expectedCash)}) exceeds safe-drop limit (${money(safeDropThreshold)})`
            : 'Live shift pulse & drawer health'
        }
        className={cn(
          chromeText.xs,
          focusRing,
          'hidden h-8 shrink-0 items-center gap-1.5 rounded-full border px-2.5 font-medium tabular-nums transition-[color,background-color,border-color,transform] duration-150 active:scale-[0.97] md:inline-flex',
          overLimit
            ? 'border-bad/40 bg-badbg text-bad'
            : nearLimit
              ? 'border-warn/40 bg-warnbg text-warn'
              : 'border-edge bg-panel2/60 text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
        )}
      >
        {overLimit ? (
          <AlertTriangleIcon aria-hidden="true" className="size-3.5 shrink-0" />
        ) : (
          <ActivityIcon aria-hidden="true" className="size-3.5 shrink-0 text-good" />
        )}
        <span className={overLimit ? 'font-semibold' : 'pos-money--price font-semibold'}>
          {overLimit ? 'Safe drop' : money(totalSales)}
        </span>
        <span className="text-ink3">·</span>
        <span>{txCount}</span>
      </button>

      {open && (
        <ErpDialog
          open
          onClose={() => {
            setOpen(false);
            setEditingLimit(false);
            setLimitDraft('');
          }}
          size="medium"
          hue="emerald"
          title="Shift pulse & drawer health"
          subtitle={`${String(session['register_name'] ?? 'Register')} · ${String(session['session_number'] ?? '')}`}
          leading={
            <span
              className={cn(
                'grid size-8 place-items-center rounded-[var(--radius)]',
                overLimit ? 'bg-badbg text-bad' : 'bg-[var(--eh-soft)] text-[var(--eh-ink)]',
              )}
            >
              <VaultIcon className="size-4" aria-hidden="true" />
            </span>
          }
          footer={
            <>
              <ErpDialogCancel>Close</ErpDialogCancel>
              <Btn
                size="sm"
                variant="ghost"
                icon={<FileSpreadsheetIcon className="size-3.5" />}
                onClick={() => {
                  setOpen(false);
                  onShiftReport();
                }}
              >
                Full X-Report
              </Btn>
              {onSafeDrop && (
                <Btn
                  size="sm"
                  variant={overLimit ? 'danger' : 'primary'}
                  icon={<ArrowUpFromLineIcon className="size-3.5" />}
                  onClick={() => {
                    setOpen(false);
                    onSafeDrop();
                  }}
                >
                  Safe drop (Pay out)
                </Btn>
              )}
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <div className="grid grid-cols-3 gap-2">
              <div className="rounded-[var(--radius)] border border-edge bg-panel2/50 p-2.5">
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Shift sales</p>
                <p className={cn(chromeText.title, 'm-0 mt-0.5 tabular-nums text-ink')}>
                  {money(totalSales)}
                </p>
                <p className={cn(chromeText.xs, 'm-0 text-ink3 tabular-nums')}>
                  {countOf(txCount, 'sale')}
                </p>
              </div>
              <div className="rounded-[var(--radius)] border border-edge bg-panel2/50 p-2.5">
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Avg basket</p>
                <p className={cn(chromeText.title, 'm-0 mt-0.5 tabular-nums text-ink')}>
                  {money(avgBasket)}
                </p>
                <p className={cn(chromeText.xs, 'm-0 inline-flex items-center gap-1 text-ink3')}>
                  <ClockIcon className="size-3" />
                  {shiftLength(session['opened_at'], Date.now()) || 'Live'}
                </p>
              </div>
              <div className="rounded-[var(--radius)] border border-edge bg-panel2/50 p-2.5">
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Cash in drawer</p>
                <p
                  className={cn(
                    chromeText.title,
                    'm-0 mt-0.5 tabular-nums',
                    overLimit ? 'text-bad' : 'text-ink',
                  )}
                >
                  {expectedCash === null ? 'Blind' : money(expectedCash)}
                </p>
                <p className={cn(chromeText.xs, 'm-0 text-ink3 tabular-nums')}>
                  Float{' '}
                  {money(summary.data?.openingBalance ?? Number(session['opening_balance']) ?? 0)}
                </p>
              </div>
            </div>

            <div
              className={cn(
                'flex flex-col gap-2 rounded-[var(--radius)] border p-3',
                overLimit
                  ? 'border-bad/40 bg-badbg/50'
                  : nearLimit
                    ? 'border-warn/40 bg-warnbg/50'
                    : 'border-edge bg-panel',
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className={cn(chromeText.xs, 'font-semibold text-ink')}>
                  Safe-drop cash guardrail
                </span>
                {canEditThreshold && onSaveThreshold && !editingLimit && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    icon={<SlidersHorizontalIcon className="size-3" />}
                    onClick={() => {
                      setLimitDraft(safeDropThreshold > 0 ? String(safeDropThreshold) : '');
                      setEditingLimit(true);
                    }}
                  >
                    {safeDropThreshold > 0 ? `Limit ${money(safeDropThreshold)}` : 'Set limit'}
                  </Btn>
                )}
              </div>

              {editingLimit ? (
                <form
                  className="flex items-end gap-2"
                  onSubmit={(e) => {
                    e.preventDefault();
                    void saveLimit();
                  }}
                >
                  <Field
                    dense
                    label="Alert when drawer reaches"
                    hint="Leave 0 or blank to disable."
                    className="flex-1"
                  >
                    <TextInput
                      inputMode="decimal"
                      value={limitDraft}
                      placeholder={formatMoney(500, currency)}
                      onChange={(e) => setLimitDraft(e.target.value)}
                    />
                  </Field>
                  <Btn size="sm" variant="quiet" onClick={() => setEditingLimit(false)}>
                    Cancel
                  </Btn>
                  <Btn
                    size="sm"
                    variant="primary"
                    type="submit"
                    loading={savingLimit}
                    icon={<CheckIcon className="size-3.5" />}
                  >
                    Save
                  </Btn>
                </form>
              ) : safeDropThreshold > 0 ? (
                <>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-panel2">
                    <div
                      className={cn(
                        'h-full rounded-full transition-all duration-300',
                        overLimit ? 'bg-bad' : nearLimit ? 'bg-warn' : 'bg-good',
                      )}
                      style={{ width: `${ratio}%` }}
                    />
                  </div>
                  <p className={cn(chromeText.xs, 'm-0 text-ink2')}>
                    {overLimit
                      ? `Drawer is at ${money(expectedCash)} — past the ${money(safeDropThreshold)} limit. Perform a Safe Drop now.`
                      : expectedCash !== null
                        ? `${money(expectedCash)} of ${money(safeDropThreshold)} drawer cash limit (${ratio}%).`
                        : `Safe drop alert configured at ${money(safeDropThreshold)}.`}
                  </p>
                </>
              ) : (
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  No drawer cash limit configured on this register. Managers can set a threshold to
                  prompt timely safe drops.
                </p>
              )}
            </div>
          </div>
        </ErpDialog>
      )}
    </>
  );
}
