import { useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { QueuedSheet } from '../lib/approvals';
import { errorText } from '../lib/format';
import type { PendingDecision } from './ApprovalDecisionSheet';

function refresh() {
  invalidateErpResources('entity:Timesheet:');
  invalidateErpResources('entity:TimesheetEntry:');
  invalidateErpResources('entity:Attendance:not-on-timesheet');
}

/**
 * The approval queue's decisions: approving one timesheet straight from its
 * row, and the confirmed ones (sending one back with a reason, approving a
 * batch) that go through the decision sheet.
 */
export function useApprovalDecisions(nameOf: (employeeId: string) => string) {
  const toast = useToast();
  const [pending, setPending] = useState<PendingDecision | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [working, setWorking] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [excluded, setExcluded] = useState<ReadonlySet<string>>(new Set());
  const submitting = useRef(false);

  const toggleExclusion = (id: string) => {
    if (submitting.current) return;
    setExcluded((previous) => {
      const next = new Set(previous);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  };

  const approve = async (sheet: QueuedSheet) => {
    if (submitting.current) return;
    submitting.current = true;
    setWorking(sheet.id);
    try {
      await callErpFunction('approveTimesheet', { id: sheet.id });
      refresh();
      toast.push(`${nameOf(sheet.employeeId)}’s timesheet approved`, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not approve the timesheet.'), 'error');
    } finally {
      submitting.current = false;
      setWorking(null);
    }
  };

  const sendBack = (sheet: QueuedSheet) => {
    setReason('');
    setError(null);
    setPending({ kind: 'reject', sheet });
  };

  const approveAll = (sheets: readonly QueuedSheet[]) => {
    setError(null);
    setExcluded(new Set());
    setPending({ kind: 'bulk', sheets });
  };

  const confirm = async () => {
    if (!pending || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError(null);
    try {
      if (pending.kind === 'reject') {
        if (!reason.trim()) return;
        await callErpFunction('rejectTimesheet', { id: pending.sheet.id, reason: reason.trim() });
        toast.push(`${nameOf(pending.sheet.employeeId)}’s timesheet sent back`, 'success');
      } else {
        let approved = 0;
        const failed: { readonly sheet: QueuedSheet; readonly message: string }[] = [];
        const selected = pending.sheets.filter((sheet) => !excluded.has(sheet.id));
        if (!selected.length) return;
        for (const sheet of selected) {
          try {
            await callErpFunction('approveTimesheet', { id: sheet.id });
            approved += 1;
          } catch (err) {
            failed.push({
              sheet,
              message: `${nameOf(sheet.employeeId)}: ${errorText(err, 'not approved')}`,
            });
          }
        }
        if (approved > 0) toast.push(`${countOf(approved, 'timesheet')} approved`, 'success');
        if (failed.length > 0) {
          refresh();
          setExcluded(new Set());
          setPending({ kind: 'bulk', sheets: failed.map((f) => f.sheet) });
          setError(failed.map((f) => f.message).join('\n'));
          return;
        }
      }
      refresh();
      setPending(null);
    } catch (err) {
      setError(errorText(err, 'That did not save.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  return {
    pending,
    reason,
    setReason,
    busy,
    working,
    error,
    excluded,
    toggleExclusion,
    approve,
    sendBack,
    approveAll,
    confirm,
    cancel: () => setPending(null),
  };
}
