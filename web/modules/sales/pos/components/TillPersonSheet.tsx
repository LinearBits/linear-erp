import { useId, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { QrCodeIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { posPinProblem } from '@erp/kit/posPin';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan, useErpRole } from '@erp/hooks/useErpSession';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { errorText } from '../lib/errors';
import { removeTillStaff, setTillPin, updateTillStaff } from '../lib/posRegisterApi';
import {
  grantableTillRoles,
  tillRoleName,
  whyNotManaged,
  type TillStaffMember,
} from '../lib/tillStaff';
import { NO_PIN, PinFields, PlaceFields, TillRoleField, type PinDraft } from './TillStaffFields';
import { StaffBadgeCardSheet } from './StaffBadgeCardSheet';

/** Whether a PIN is set, or how long wrong ones keep the person out. */
export function PinState({ member }: { readonly member: TillStaffMember }) {
  if (member.lockedUntil) {
    return (
      <>
        Locked until <Timestamp value={member.lockedUntil} show="time" />
      </>
    );
  }
  return <>{member.hasPin ? 'Set' : 'Not set'}</>;
}

/** Sets a PIN on its own: it takes effect at once, unlike the rest of the sheet. */
function PinForm({
  member,
  draft,
  onDraft,
  onBusy,
  onSaved,
}: {
  readonly member: TillStaffMember;
  readonly draft: PinDraft;
  readonly onDraft: (draft: PinDraft) => void;
  readonly onBusy: (busy: boolean) => void;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(!member.hasPin);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || posPinProblem(draft.pin, draft.again)) return;
    setBusy(true);
    onBusy(true);
    setError(null);
    try {
      await setTillPin(member.employeeId, draft.pin);
      toast.push(`New PIN set for ${member.name}. It works at once.`, 'success');
      onDraft(NO_PIN);
      setOpen(false);
      onSaved();
    } catch (err) {
      setError(errorText(err, 'The PIN was not set.'));
    } finally {
      setBusy(false);
      onBusy(false);
    }
  };

  return (
    <div className="space-y-3 border-b border-edge pb-4">
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h3 className={cn(chromeText.sm, 'font-medium text-ink')}>
            PIN: <PinState member={member} />
          </h3>
          {member.lockedUntil && (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Too many wrong PINs. A new one lets them in at once.
            </p>
          )}
        </div>
        {!open && (
          <Btn size="sm" variant="quiet" onClick={() => setOpen(true)}>
            Set a new PIN
          </Btn>
        )}
      </div>
      {open && (
        <form onSubmit={(e) => void save(e)} className="space-y-3">
          <PinFields draft={draft} onChange={onDraft} />
          {error && <ErpFormError>{error}</ErpFormError>}
          <Btn
            type="submit"
            size="sm"
            variant="primary"
            loading={busy}
            disabled={posPinProblem(draft.pin, draft.again) !== ''}
          >
            Set PIN
          </Btn>
        </form>
      )}
    </div>
  );
}

/** One person's till access: PIN, role, badge, where they may work, and taking it away. */
export function TillPersonSheet({
  member,
  onClose,
  onChanged,
}: {
  readonly member: TillStaffMember;
  readonly onClose: () => void;
  readonly onChanged: () => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const caller = useErpRole();
  const formId = useId();
  const [role, setRole] = useState(member.role);
  const [badgeId, setBadgeId] = useState(member.badgeId);
  const [pin, setPin] = useState(NO_PIN);
  const [showingBadgeCard, setShowingBadgeCard] = useState(false);
  const [places, setPlaces] = useState({
    registerIds: member.registerIds,
    warehouseIds: member.warehouseIds,
  });
  const dirty = useEdited(role, badgeId, places, pin);
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pinBusy, setPinBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const refused = whyNotManaged(caller, member);

  const run = async (change: () => Promise<unknown>, done: string, failed: string) => {
    setBusy(true);
    setError(null);
    try {
      await change();
      toast.push(done, 'success');
      onChanged();
      onClose();
    } catch (err) {
      setRemoving(false);
      setError(errorText(err, failed));
    } finally {
      setBusy(false);
    }
  };
  const save = (e: FormEvent) => {
    e.preventDefault();
    if (busy || pinBusy) return;
    if (pin.pin || pin.again) {
      setError('The new PIN is not set yet. Press Set PIN or clear it, then save.');
      return;
    }
    void run(
      () =>
        updateTillStaff(member.employeeId, {
          ...(role !== member.role ? { pos_role: role } : {}),
          // The badge is left out of the list for somebody who may not read HR records.
          ...(badgeId.trim() !== member.badgeId ? { badge_id: badgeId.trim() } : {}),
          allowed_register_ids: places.registerIds,
          allowed_warehouse_ids: places.warehouseIds,
        }),
      `${member.name}'s till access is saved.`,
      'The changes were not saved.',
    );
  };

  return (
    <>
      <Sheet
        open
        onClose={onClose}
        dirty={dirty}
        busy={busy || pinBusy}
        title={member.name}
        subtitle={[tillRoleName(member.role), member.tillOnly && 'till only, no ERP access']
          .filter(Boolean)
          .join(' · ')}
        footer={
          refused ? undefined : (
            <>
              <Btn
                variant="danger"
                className="mr-auto"
                onClick={() => setRemoving(true)}
                disabled={busy || pinBusy}
              >
                Remove from the till
              </Btn>
              <Btn variant="primary" type="submit" form={formId} loading={busy && !removing}>
                Save
              </Btn>
            </>
          )
        }
      >
        {refused ? (
          <p className={cn(chromeText.sm, 'text-ink2')}>
            {refused}{' '}
            {member.isYou && (
              <Link className="underline" to={erpModulePath('hr', 'me')}>
                Open Me
              </Link>
            )}
          </p>
        ) : (
          <div className="space-y-4">
            <PinForm
              member={member}
              draft={pin}
              onDraft={setPin}
              onBusy={setPinBusy}
              onSaved={onChanged}
            />
            <form id={formId} onSubmit={save} className="space-y-4">
              {member.tillOnly ? (
                <TillRoleField roles={grantableTillRoles(caller)} value={role} onChange={setRole} />
              ) : (
                <p className={cn(chromeText.sm, 'text-ink2')}>
                  Works the till as {tillRoleName(member.role).toLowerCase()}, from the roles on
                  their ERP account
                  {member.accountRoles.length > 0 && `: ${member.accountRoles.join(', ')}`}.{' '}
                  {can('user_roles:view') && member.userId && (
                    <Link
                      className="underline"
                      to={erpModulePath('access', `person/${encodeURIComponent(member.userId)}`)}
                    >
                      Add or change roles
                    </Link>
                  )}
                </p>
              )}
              <Field label="Badge" hint="Scan it, or type its number. Leave empty for none.">
                <div className="flex items-center gap-2">
                  <TextInput
                    value={badgeId}
                    onChange={(e) => setBadgeId(e.target.value)}
                    onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
                    autoComplete="off"
                    className="flex-1"
                  />
                  {member.badgeId && (
                    <Btn
                      type="button"
                      size="sm"
                      variant="quiet"
                      icon={<QrCodeIcon className="size-3.5" />}
                      onClick={() => setShowingBadgeCard(true)}
                    >
                      QR card
                    </Btn>
                  )}
                </div>
              </Field>
              <PlaceFields draft={places} onChange={setPlaces} />
              {error && <ErpFormError>{error}</ErpFormError>}
            </form>
          </div>
        )}
      </Sheet>
      <ConfirmDialog
        open={removing}
        title={`Remove ${member.name} from the till?`}
        body="Their PIN and badge stop working at once. They stay on the staff list, and their past sales keep their name."
        confirmLabel="Remove from the till"
        busy={busy}
        onConfirm={() =>
          void run(
            () => removeTillStaff(member.employeeId),
            `${member.name} can no longer open the till.`,
            'They were not removed.',
          )
        }
        onClose={() => setRemoving(false)}
      />
      {showingBadgeCard && (
        <StaffBadgeCardSheet member={member} onClose={() => setShowingBadgeCard(false)} />
      )}
    </>
  );
}
