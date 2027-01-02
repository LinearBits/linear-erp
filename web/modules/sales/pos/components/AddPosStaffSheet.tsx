import { useId, useMemo, useState, type FormEvent } from 'react';
import { Btn, DialogTemplateRail, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { posPinProblem } from '@erp/kit/posPin';
import { useErpRole } from '@erp/hooks/useErpSession';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { errorText } from '../lib/errors';
import { addTillStaff } from '../lib/posRegisterApi';
import { grantableTillRoles } from '../lib/tillStaff';
import { NO_PIN, PinFields, PlaceFields, TillRoleField, type PlaceDraft } from './TillStaffFields';
import { TILL_STAFF_PRESETS, tillStaffRailItems } from './tillStaffPresets';

type Who = 'new' | 'employee';

const EVERYWHERE: PlaceDraft = { registerIds: [], warehouseIds: [] };

/**
 * Lets somebody open the till with a PIN or badge: a new person, who gets an
 * account for the till only, or one already on the staff list.
 */
export function AddPosStaffSheet({
  employeeId: asked = '',
  onClose,
  onAdded,
}: {
  /** Somebody already on the staff list, to start from. */
  readonly employeeId?: string | undefined;
  readonly onClose: () => void;
  readonly onAdded: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const roles = grantableTillRoles(useErpRole());
  const [who, setWho] = useState<Who>(asked ? 'employee' : 'new');
  const [fullName, setFullName] = useState('');
  const [employeeId, setEmployeeId] = useState(asked);
  const [role, setRole] = useState('cashier');
  const [presetId, setPresetId] = useState<string | null>('front-cashier');
  const railItems = useMemo(() => tillStaffRailItems(roles.map((r) => r.value)), [roles]);
  const [pin, setPin] = useState(NO_PIN);
  const [badgeId, setBadgeId] = useState('');
  const [places, setPlaces] = useState(EVERYWHERE);
  const dirty = useEdited(who, fullName, employeeId, role, pin, badgeId, places);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const person = who === 'new' ? fullName.trim() : employeeId;
  const ready = person !== '' && posPinProblem(pin.pin, pin.again) === '';

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || !ready) return;
    setBusy(true);
    setError(null);
    try {
      await addTillStaff({
        ...(who === 'new' ? { full_name: person } : { employee_id: person }),
        pin: pin.pin,
        pos_role: role,
        ...(badgeId.trim() ? { badge_id: badgeId.trim() } : {}),
        ...(places.registerIds.length ? { allowed_register_ids: places.registerIds } : {}),
        ...(places.warehouseIds.length ? { allowed_warehouse_ids: places.warehouseIds } : {}),
      });
      toast.push(
        who === 'new' ? `${person} can open the till.` : 'They can open the till now.',
        'success',
      );
      onAdded();
      onClose();
    } catch (err) {
      setError(errorText(err, 'They were not added.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpDialog
      open
      size="large"
      hue="emerald"
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      title="Add till staff"
      subtitle="They open a paired till with their PIN or badge. Tell them the PIN in person."
      sideRailOpen={railItems.length > 0}
      sideRail={
        railItems.length > 0 ? (
          <DialogTemplateRail
            title="Till role templates"
            items={railItems}
            activeId={presetId}
            onSelect={(item) => {
              const p = TILL_STAFF_PRESETS.find((x) => x.id === item.id);
              if (!p) return;
              setPresetId(p.id);
              setRole(p.posRole);
              if (!badgeId.trim()) setBadgeId(p.badgePrefix);
            }}
          />
        ) : undefined
      }
      footer={
        <>
          <ErpDialogCancel />
          <Btn variant="primary" type="submit" form={formId} loading={busy} disabled={!ready}>
            {busy ? 'Adding…' : 'Add to the till'}
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="space-y-4">
        <Segments<Who>
          label="Who"
          options={[
            { value: 'new', label: 'Somebody new' },
            { value: 'employee', label: 'On the staff list' },
          ]}
          value={who}
          onChange={setWho}
        />
        {who === 'new' ? (
          <Field
            label="Full name"
            required
            hint="They join the staff list too, without ERP access."
          >
            <TextInput
              placeholder="Sam Carter"
              value={fullName}
              onChange={(e) => setFullName(e.target.value)}
              autoComplete="off"
              required
            />
          </Field>
        ) : (
          <Field
            label="Employee"
            required
            hint="With an ERP account, their role there decides what they may do at the till."
          >
            <RefPicker
              entity="Employee"
              name="employee_id"
              label="Employee"
              value={employeeId}
              onChange={setEmployeeId}
              allowCreate={false}
              placeholder="Search by name"
            />
          </Field>
        )}
        <TillRoleField roles={roles} value={role} onChange={setRole} />
        <PinFields draft={pin} onChange={setPin} />
        <Field label="Badge" hint="Scan it, or type its number. Leave empty for none.">
          <TextInput
            value={badgeId}
            onChange={(e) => setBadgeId(e.target.value)}
            // A scanner ends with Enter; the form is not finished yet.
            onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
            autoComplete="off"
          />
        </Field>
        <PlaceFields draft={places} onChange={setPlaces} />
        {error && <ErpFormError>{error}</ErpFormError>}
      </form>
    </ErpDialog>
  );
}
