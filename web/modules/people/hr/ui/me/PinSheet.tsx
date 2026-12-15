import { useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { errorText } from '../../lib/errors';

/** Changes the caller's own POS / kiosk PIN (`changeEmployeePIN` with `self`). */
export function PinSheet({
  open,
  onClose,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [oldPin, setOldPin] = useState('');
  const [newPin, setNewPin] = useState('');
  const [busy, setBusy] = useState(false);
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!newPin.trim()) return;
    setBusy(true);
    try {
      await callErpFunction('changeEmployeePIN', {
        self: true,
        old_pin: oldPin.trim(),
        new_pin: newPin.trim(),
      });
      toast.push('POS / kiosk PIN updated.', 'success');
      onClose();
      setOldPin('');
      setNewPin('');
    } catch (err) {
      toast.push(errorText(err, 'Could not update your PIN.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      open={open}
      onClose={onClose}
      title="Change POS / kiosk PIN"
      subtitle="Used to switch cashiers or unlock till overrides."
    >
      <ErpStack as="form" onSubmit={(e) => void save(e)}>
        <Field label="Current PIN" hint="Leave blank if no PIN has been set yet.">
          <TextInput
            type="password"
            inputMode="numeric"
            autoComplete="current-password"
            value={oldPin}
            onChange={(e) => setOldPin(e.target.value)}
          />
        </Field>
        <Field label="New PIN" required>
          <TextInput
            type="password"
            inputMode="numeric"
            autoComplete="new-password"
            value={newPin}
            onChange={(e) => setNewPin(e.target.value)}
            required
          />
        </Field>
        <div className="flex justify-end gap-2">
          <Btn type="button" variant="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </Btn>
          <Btn type="submit" variant="primary" disabled={!newPin.trim()} loading={busy}>
            Update PIN
          </Btn>
        </div>
      </ErpStack>
    </Sheet>
  );
}
