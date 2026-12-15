import { useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { previousMonth } from '../lib/depreciation';
import { isMonth, runOutcome } from '../lib/format';

interface RunResult {
  readonly through?: string;
  readonly posted?: readonly Readonly<Record<string, unknown>>[] | null;
  readonly failed?: readonly { readonly schedule_id?: string; readonly error?: string }[] | null;
}

/** Everything a period-end run changes: its entries, the schedules and assets, and the books. */
const RUN_INVALIDATES = [
  'entity:DepreciationEntry:',
  'entity:DepreciationSchedule:',
  'entity:FixedAsset:',
  'entity:JournalEntry:',
  'entity:TransactionLedger:',
  'fn:getBalanceSheet:',
  'fn:getProfitLoss:',
  'fn:getTrialBalance:',
] as const;

/**
 * The period-end depreciation run: the month to run through, the call, and its
 * outcome. Kept by the page so the result outlives a hidden inspector.
 */
export function useDepreciationRun() {
  const toast = useToast();
  const today = localIsoDay();
  const [month, pickMonth] = useState(() => previousMonth(today));
  const [monthError, setMonthError] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<RunResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const inFlight = useRef(false);

  const setMonth = (next: string) => {
    pickMonth(next);
    setMonthError(null);
  };

  const run = async () => {
    if (inFlight.current) return;
    if (!isMonth(month)) {
      setMonthError('Pick the month to depreciate through.');
      return;
    }
    inFlight.current = true;
    setRunning(true);
    setMonthError(null);
    setError(null);
    try {
      const res = await callErpFunction<RunResult>('runDepreciation', { period: month });
      setResult(res);
      for (const prefix of RUN_INVALIDATES) invalidateErpResources(prefix);
      const outcome = runOutcome(res.posted?.length ?? 0, res.failed?.length ?? 0);
      toast.push(outcome.message, outcome.tone);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'Depreciation did not run.');
    } finally {
      inFlight.current = false;
      setRunning(false);
    }
  };

  return { today, month, setMonth, monthError, running, result, error, run } as const;
}

export type DepreciationRun = ReturnType<typeof useDepreciationRun>;
