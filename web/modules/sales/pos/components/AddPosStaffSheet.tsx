import { useId, useState, type FormEvent } from 'react';
import { Btn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { errorText } from '../lib/errors';

/** Creates a POS-only staff member with PIN/badge access and optional shop-location restrictions. */
export function AddPosStaffSheet({
  onClose,
  onCreated,
}: {
  readonly onClose: () => void;
  readonly onCreated: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [fullName, setFullName] = useState('');
  const [pin, setPin] = useState('');
  const [badgeId, setBadgeId] = useState('');
  const [posRole, setPosRole] = useState('cashier');
  const [allowedWarehouses, setAllowedWarehouses] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const warehouses = useErpResource('entity:Warehouse:pos-staff-scope', (signal) =>
    listEntities('Warehouse', { size: 100, sort: 'name', fields: ['id', 'name', 'code'], signal }),
  );
  const locations = warehouses.data?.items ?? [];

  const toggleLocation = (id: string) => {
    setAllowedWarehouses((cur) =>
      cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id],
    );
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || !fullName.trim() || !pin.trim()) return;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('createPosStaff', {
        full_name: fullName.trim(),
        pin: pin.trim(),
        pos_role: posRole,
        ...(badgeId.trim() ? { badge_id: badgeId.trim() } : {}),
        ...(allowedWarehouses.length > 0 ? { allowed_warehouse_ids: allowedWarehouses } : {}),
      });
      toast.push(`${fullName.trim()} added as POS staff.`, 'success');
      onCreated();
      onClose();
    } catch (err) {
      setError(errorText(err, 'Could not create POS staff member.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : onClose}
      title="Add POS staff"
      subtitle="Creates a till-only employee (PIN/badge login on paired POS terminals; no ERP back-office login)."
      footer={
        <>
          <Btn variant="quiet" onClick={onClose} disabled={busy}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" form={formId} loading={busy}>
            {busy ? 'Creating…' : 'Add POS staff'}
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="space-y-4">
        <Field label="Full name" required>
          <TextInput
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            placeholder="e.g. Sara Mansour"
            required
          />
        </Field>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="POS PIN" hint="4 to 8 digits." required>
            <TextInput
              type="password"
              inputMode="numeric"
              value={pin}
              onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 8))}
              placeholder="4821"
              required
            />
          </Field>
          <Field label="Badge ID (optional)">
            <TextInput
              value={badgeId}
              onChange={(e) => setBadgeId(e.target.value)}
              placeholder="BADGE-104"
            />
          </Field>
        </div>
        <Field label="Till role">
          <select
            className={INPUT_CLS}
            value={posRole}
            onChange={(e) => setPosRole(e.target.value)}
          >
            <option value="cashier">Cashier</option>
            <option value="supervisor">Supervisor</option>
            <option value="pos_admin">POS Admin</option>
          </select>
        </Field>
        {locations.length > 0 && (
          <fieldset className="space-y-2">
            <legend className="text-xs font-medium text-ink2">
              Allowed shop locations (leave unchecked for all locations)
            </legend>
            <div className="grid gap-1.5 sm:grid-cols-2">
              {locations.map((loc) => {
                const id = String(loc.id);
                const checked = allowedWarehouses.includes(id);
                return (
                  <label
                    key={id}
                    className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2 text-xs text-ink"
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleLocation(id)}
                    />
                    <span className="truncate">{String(loc['name'] ?? loc['code'] ?? id)}</span>
                  </label>
                );
              })}
            </div>
          </fieldset>
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
      </form>
    </Sheet>
  );
}
