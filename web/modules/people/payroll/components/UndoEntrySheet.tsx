import { useState } from 'react';
import { TextArea, Field } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { SaveSheet } from '@erp/components/SaveSheet';

/** Undoes a repayment or a write-off: the amount is owed again. */
export function UndoEntrySheet({
  entryId,
  what,
  onClose,
  onDone,
}: {
  readonly entryId: string;
  /** "Paid back, 12 Jun 2026, $200.00". */
  readonly what: string;
  readonly onClose: () => void;
  readonly onDone: () => void;
}) {
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState(false);
  const [saving, setSaving] = useState(false);
  return (
    <SaveSheet
      title="Undo this entry"
      subtitle={`${what}. The amount is owed again, and is added after the last deduction. The ledger gets a correcting entry.`}
      saveLabel="Undo it"
      saved="Undone. The amount is owed again."
      changed={reason !== ''}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        setMissing(!reason.trim());
        return Boolean(reason.trim());
      }}
      save={() =>
        callErpFunction('reverseEmployeeLoanEntry', { entry_id: entryId, reason: reason.trim() })
      }
      onClose={onClose}
      onDone={onDone}
    >
      <Field label="Why" required error={missing ? 'Say why it is undone.' : undefined}>
        <TextArea
          placeholder="Entered twice for the same week."
          value={reason}
          rows={3}
          required
          autoFocus
          disabled={saving}
          onChange={(e) => {
            setReason(e.target.value);
            setMissing(false);
          }}
        />
      </Field>
    </SaveSheet>
  );
}
