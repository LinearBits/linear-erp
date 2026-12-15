import { useState } from 'react';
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

  const approve = async (sheet: QueuedSheet) => {
    setWorking(sheet.id);
    try {
      await callErpFunction('approveTimesheet', { id: sheet.id });
      refresh();
      toast.push(`${nameOf(sheet.employeeId)}’s timesheet approved`, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not approve the timesheet.'), 'error');
    } finally {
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
    setPending({ kind: 'bulk', sheets });
  };

  const confirm = async () => {
    if (!pending) return;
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
        for (const sheet of pending.sheets) {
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
    approve,
    sendBack,
    approveAll,
    confirm,
    cancel: () => setPending(null),
  };
}
