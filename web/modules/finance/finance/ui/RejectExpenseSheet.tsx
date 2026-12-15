import { Btn, Field, TextArea } from '@linearbits/sdk/ui';
import { Sheet } from '@erp/components/Sheet';
import type { ExpenseRow } from '../lib/expenses';
import { expenseCategoryLabel as categoryLabel } from '../paymentOptions';
import { Notice } from './Notice';

/**
 * Asks why an expense is rejected; the claimant sees the reason and can submit
 * it again. A rejection that fails stays open with its reason and the `error`.
 */
export function RejectExpenseSheet({
  item,
  reason,
  busy,
  error,
  money,
  onReason,
  onReject,
  onClose,
}: {
  /** The expense being rejected; the sheet is closed without one. */
  readonly item: ExpenseRow | null;
  readonly reason: string;
  readonly busy: boolean;
  readonly error?: string | null | undefined;
  readonly money: (value: number) => string;
  readonly onReason: (reason: string) => void;
  readonly onReject: (item: ExpenseRow) => void;
  readonly onClose: () => void;
}) {
  return (
    <Sheet
      open={item !== null}
      onClose={onClose}
      title="Reject expense"
      subtitle={
        item
          ? `${item.description || categoryLabel(item.category)} · ${money(item.amount)}`
          : undefined
      }
      footer={
        <>
          <Btn variant="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </Btn>
          <Btn
            variant="danger"
            disabled={!reason.trim()}
            loading={busy}
            onClick={() => {
              if (item) onReject(item);
            }}
          >
            {busy ? 'Rejecting…' : 'Reject'}
          </Btn>
        </>
      }
    >
      {error && <Notice className="mb-2">{error}</Notice>}
      <Field
        label="Why is it rejected?"
        hint="The person who claimed it sees this and can submit it again."
        required
      >
        <TextArea value={reason} onChange={(e) => onReason(e.target.value)} rows={4} />
      </Field>
    </Sheet>
  );
}
