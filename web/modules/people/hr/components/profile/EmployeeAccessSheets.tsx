import { useState, type FormEvent } from 'react';
import { KeyRoundIcon, Link2Icon } from 'lucide-react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { pinDigits, posPinProblem } from '@erp/kit/posPin';
import { callErpFunction } from '@erp-platform/api/client';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { errorText } from '../../lib/errors';
import { text } from '../../lib/raw';

/**
 * Sets or resets an employee's POS / kiosk PIN (`changeEmployeePIN` with
 * `employee_id`): how new staff get their first PIN for the till and manager
 * approvals.
 */
export function EmployeePinSheet({
  open,
  onClose,
  employeeId,
  name,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly employeeId: string;
  readonly name: string;
}) {
  const toast = useToast();
  const [pin, setPin] = useState('');
  const [again, setAgain] = useState('');
  const [busy, setBusy] = useState(false);
  const problem = pin && again ? posPinProblem(pin, again) : '';
  const close = () => {
    setPin('');
    setAgain('');
    onClose();
  };
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || posPinProblem(pin, again)) return;
    setBusy(true);
    try {
      await callErpFunction('changeEmployeePIN', { employee_id: employeeId, new_pin: pin });
      toast.push(`POS PIN set for ${name}.`, 'success');
      close();
    } catch (err) {
      toast.push(errorText(err, 'Could not set the PIN.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      open={open}
      onClose={close}
      dirty={pin !== '' || again !== ''}
      busy={busy}
      title="Set POS PIN"
      subtitle={`${name} signs in at the till and approves overrides with it. Tell them the PIN in person.`}
    >
      <ErpStack as="form" onSubmit={(e) => void save(e)}>
        <Field label="New PIN" required hint="4 to 8 digits." error={problem || undefined}>
          <TextInput
            type="password"
            inputMode="numeric"
            autoComplete="new-password"
            value={pin}
            disabled={busy}
            onChange={(e) => setPin(pinDigits(e.target.value))}
            required
          />
        </Field>
        <Field label="Repeat the PIN" required>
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
          <Btn
            type="submit"
            variant="primary"
            disabled={Boolean(posPinProblem(pin, again))}
            loading={busy}
          >
            Set PIN
          </Btn>
        </div>
      </ErpStack>
    </Sheet>
  );
}

/**
 * Links a login to this employee record (`updateUser` with `employee_id`):
 * the person then works the till, sees their payslips and clocks in as this
 * employee. A login already linked elsewhere moves here.
 */
export function LinkLoginSheet({
  open,
  onClose,
  employeeId,
  name,
  currentUserId,
  onLinked,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly employeeId: string;
  readonly name: string;
  readonly currentUserId: string;
  readonly onLinked: () => void;
}) {
  const toast = useToast();
  const [userId, setUserId] = useState('');
  const [busy, setBusy] = useState(false);
  const close = () => {
    setUserId('');
    onClose();
  };
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !userId || userId === currentUserId) return;
    setBusy(true);
    try {
      await callErpFunction('updateUser', { user_id: userId, employee_id: employeeId });
      toast.push(`Login linked to ${name}.`, 'success');
      onLinked();
      close();
    } catch (err) {
      toast.push(errorText(err, 'Could not link the login.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      open={open}
      onClose={close}
      dirty={userId !== ''}
      busy={busy}
      title={currentUserId ? 'Change linked login' : 'Link a login'}
      subtitle={`The login that works as ${name}: at the till, on their payslips and when clocking in.`}
    >
      <ErpStack as="form" onSubmit={(e) => void save(e)}>
        <Field
          label="Login"
          required
          hint="A member of this company. Invite them first if they have no login."
        >
          <RefPicker
            entity="User"
            name="user_id"
            label="Login"
            value={userId}
            onChange={setUserId}
            allowCreate={false}
            placeholder="Search by name or email"
          />
        </Field>
        <div className="flex justify-end gap-2">
          <SheetCancel />
          <Btn
            type="submit"
            variant="primary"
            disabled={!userId || userId === currentUserId}
            loading={busy}
          >
            Link login
          </Btn>
        </div>
      </ErpStack>
    </Sheet>
  );
}

/**
 * The profile's access actions: the till, and the login that works as this
 * employee (users:edit). Who manages the till gets its staff page, with the
 * role, badge and registers; HR alone (employees:edit) sets the PIN.
 */
export function EmployeeAccessActions({
  record,
  name,
  canSetPin,
  canManageTill,
  canLinkLogin,
  onChanged,
}: {
  readonly record: ErpRecord;
  readonly name: string;
  readonly canSetPin: boolean;
  readonly canManageTill: boolean;
  readonly canLinkLogin: boolean;
  readonly onChanged: () => void;
}) {
  const [sheet, setSheet] = useState<'pin' | 'login' | null>(null);
  const employeeId = text(record['id']);
  const userId = text(record['user_id']);
  if (!employeeId || (!canSetPin && !canManageTill && !canLinkLogin)) return null;
  return (
    <>
      {canManageTill && (
        <ButtonLink
          to={`${erpModulePath('pos', 'staff')}?person=${encodeURIComponent(employeeId)}`}
          variant="quiet"
          icon={<KeyRoundIcon className="size-3.5" />}
        >
          Till access
        </ButtonLink>
      )}
      {canSetPin && !canManageTill && (
        <Btn
          size="sm"
          variant="quiet"
          icon={<KeyRoundIcon className="size-3.5" />}
          onClick={() => setSheet('pin')}
        >
          Set POS PIN
        </Btn>
      )}
      {canLinkLogin && (
        <Btn
          size="sm"
          variant="quiet"
          icon={<Link2Icon className="size-3.5" />}
          onClick={() => setSheet('login')}
        >
          {userId ? 'Change login' : 'Link login'}
        </Btn>
      )}
      <EmployeePinSheet
        open={sheet === 'pin'}
        onClose={() => setSheet(null)}
        employeeId={employeeId}
        name={name}
      />
      <LinkLoginSheet
        open={sheet === 'login'}
        onClose={() => setSheet(null)}
        employeeId={employeeId}
        name={name}
        currentUserId={userId}
        onLinked={onChanged}
      />
    </>
  );
}
