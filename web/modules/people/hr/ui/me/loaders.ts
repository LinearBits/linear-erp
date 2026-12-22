import { localIsoDay } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { readMyLoans } from '../../lib/myLoans';
import { readMyPayslips } from '../../lib/payslips';
import {
  readMyClock,
  readMyLeave,
  readMyReviews,
  readMyShifts,
  readMyTraining,
} from '../../lib/selfService';

/* One loader per self-service key, so the tiles and the panels share a read. */

export const loadMyClock = async (signal: AbortSignal) =>
  readMyClock(await callErpFunction<unknown>('getMyAttendance', {}, signal));
export const loadMyLeave = async (signal: AbortSignal) =>
  readMyLeave(await callErpFunction<unknown>('getMyLeave', {}, signal));
export const loadMyShifts = async (signal: AbortSignal) =>
  readMyShifts(await callErpFunction<unknown>('getMyShifts', {}, signal));
export const loadMyReviews = async (signal: AbortSignal) =>
  readMyReviews(await callErpFunction<unknown>('getMyReviews', {}, signal));
export const loadMyTraining = async (signal: AbortSignal) =>
  readMyTraining(await callErpFunction<unknown>('getMyTraining', {}, signal));
export const loadMyLoans = async (signal: AbortSignal) =>
  readMyLoans(await callErpFunction<unknown>('getMyLoans', {}, signal));
export const loadMyPayslips = (year: number) => async (signal: AbortSignal) =>
  readMyPayslips(await callErpFunction<unknown>('getMyPayslips', { year }, signal));

/**
 * The reads behind the headline tiles: leave, and the shifts, this year's
 * payslips, reviews, and training of the backend modules that are on.
 * `enabled` false makes none of them.
 */
export function useMyReads(enabled = true) {
  const on = useBackendModuleOn();
  const year = Number(localIsoDay().slice(0, 4));
  const leave = useErpResource(enabled ? 'hr:my-leave' : null, loadMyLeave);
  const shifts = useErpResource(enabled && on('scheduling') ? 'hr:my-shifts' : null, loadMyShifts);
  const payslips = useErpResource(
    enabled && on('payroll') ? `hr:my-payslips:${year}` : null,
    loadMyPayslips(year),
  );
  const reviews = useErpResource(
    enabled && on('performance') ? 'hr:my-reviews' : null,
    loadMyReviews,
  );
  const training = useErpResource(
    enabled && on('training') ? 'hr:my-training' : null,
    loadMyTraining,
  );
  return { year, leave, shifts, payslips, reviews, training };
}
