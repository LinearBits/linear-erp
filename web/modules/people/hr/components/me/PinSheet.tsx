import { useState, type FormEvent } from 'react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { pinDigits, posPinProblem } from '@erp/kit/posPin';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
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
  const [again, setAgain] = useState('');
  const [busy, setBusy] = useState(false);
  const problem = posPinProblem(newPin, again);
  const close = () => {
    setOldPin('');
    setNewPin('');
    setAgain('');
    onClose();
  };
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || problem) return;
    setBusy(true);
    try {
      await callErpFunction('changeEmployeePIN', {
        self: true,
        old_pin: oldPin,
        new_pin: newPin,
      });
      toast.push('Your till PIN is changed.', 'success');
      close();
    } catch (err) {
      toast.push(errorText(err, 'Could not update your PIN.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      open={open}
      onClose={close}
      dirty={oldPin !== '' || newPin !== '' || again !== ''}
      busy={busy}
      title="Change your till PIN"
      subtitle="You open the till and approve at it with this PIN."
    >
      <ErpStack as="form" onSubmit={(e) => void save(e)}>
        <Field label="Current PIN" hint="Leave blank to set your first PIN.">
          <TextInput
            type="password"
            inputMode="numeric"
            autoComplete="current-password"
            value={oldPin}
            disabled={busy}
            onChange={(e) => setOldPin(pinDigits(e.target.value))}
          />
        </Field>
        <Field
          label="New PIN"
          required
          hint="4 to 8 digits."
          error={(newPin && again && problem) || undefined}
        >
          <TextInput
            type="password"
            inputMode="numeric"
            autoComplete="new-password"
            value={newPin}
            disabled={busy}
            onChange={(e) => setNewPin(pinDigits(e.target.value))}
            required
          />
        </Field>
        <Field label="Repeat the new PIN" required>
          <TextInput
            type="password"
            inputMode="numeric"
            autoComplete="new-password"
            value={again}
            disabled={busy}
            onChange={(e) => setAgain(pinDigits(e.target.value))}
            required
          />
        </Field>
        <div className="flex justify-end gap-2">
          <SheetCancel />
          <Btn type="submit" variant="primary" disabled={problem !== ''} loading={busy}>
            Update PIN
          </Btn>
        </div>
      </ErpStack>
    </Sheet>
  );
}
