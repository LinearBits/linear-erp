import { useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { BadgeCheckIcon, UserCircleIcon, UserXIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { sessionRoleNames } from '@erp/kit/roleAccess';
import { useErpBootstrap, useErpCompany } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  SELF_SERVICE_FIELDS,
  calendarDayLabel,
  initialsOf,
  readMyEmployee,
  selfServiceDraft,
  selfServiceError,
  selfServicePatch,
  type MyEmployee,
  type SelfServiceDraft,
} from '../lib/myProfile';
import { errorText } from '../lib/common';
import { SettingsSectionNav } from '../components/BusinessSettingsLayout';
import { SettingRow, SettingRows, SETTINGS_COLUMN } from '../components/SettingRows';
import { FactRow, SaveBar } from '../components/SettingsParts';
import { useSettingFocus } from '../components/useSettingFocus';
import { useSettingsDraftGuard } from '../components/useSettingsDraftGuard';
import { useMe } from '../lib/data';
import {
  useFocusKeeper,
  useInvalidFocus,
  useSaveError,
  useSettingsDraft,
} from '../components/settingsForm';

const SECTIONS = [
  { id: 'contact-details', label: 'Contact details' },
  { id: 'account-details', label: 'Account details' },
] as const;

/** An account timestamp with its full value as a tooltip; "—" when unset (the zero time counts as unset). */
function when(value: unknown, show: 'datetime' | 'date'): ReactNode {
  if (typeof value !== 'string' || !value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime()) || date.getUTCFullYear() < 1971) return '—';
  return <Timestamp value={value} show={show} />;
}

const str = (value: unknown) => (typeof value === 'string' && value.trim() ? value.trim() : '');

function SelfServiceForm({ employee }: { readonly employee: MyEmployee }) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const initial = useMemo(() => selfServiceDraft(employee), [employee]);
  const { draft, saved, setDraft, discard, markSaved } =
    useSettingsDraft<SelfServiceDraft>(initial);
  const [error, setError] = useSaveError(saved);
  const [saving, setSaving] = useState(false);
  const holdFocus = useFocusKeeper(formRef, saving);
  const reportInvalid = useInvalidFocus(formRef);
  const patch = selfServicePatch(saved, draft);
  const dirty = Object.keys(patch).length > 0;
  const prompt = useSettingsDraftGuard(dirty);
  const fieldErrors = Object.fromEntries(
    SELF_SERVICE_FIELDS.map((f) => [f.key, selfServiceError(f.key, draft[f.key])]),
  ) as Record<keyof SelfServiceDraft, string | null>;
  const invalid = Object.values(fieldErrors).some(Boolean);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!dirty || saving) return;
    if (invalid) {
      reportInvalid();
      return;
    }
    holdFocus();
    setSaving(true);
    setError(null);
    try {
      await callErpFunction('updateMyEmployeeProfile', patch);
      markSaved(draft);
      invalidateErpResources('settings:my-employee');
      toast.push('Your profile is saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save your profile.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form
      ref={formRef}
      tabIndex={-1}
      onSubmit={(e) => void submit(e)}
      aria-label="Your contact details"
      className="outline-none"
    >
      <SettingRows>
        {SELF_SERVICE_FIELDS.map((field) => (
          <SettingRow
            key={field.key}
            label={field.label}
            error={fieldErrors[field.key] ?? undefined}
            hint={field.kind === 'url' ? 'A link to a square photo (https://…).' : undefined}
          >
            {(id) => (
              <TextInput
                id={id}
                name={field.key}
                type={field.kind === 'phone' ? 'tel' : field.kind === 'url' ? 'url' : 'text'}
                autoComplete={field.key === 'phone' ? 'tel' : 'off'}
                disabled={saving}
                value={draft[field.key]}
                onChange={(e) => setDraft((prev) => ({ ...prev, [field.key]: e.target.value }))}
              />
            )}
          </SettingRow>
        ))}
      </SettingRows>
      {error && (
        <div className="px-[var(--erp-panel-pad,0.75rem)] pb-2">
          <ErpFormError>{error}</ErpFormError>
        </div>
      )}
      <SaveBar
        dirty={dirty}
        saving={saving}
        saveLabel="Save"
        onDiscard={() => {
          holdFocus();
          discard();
        }}
      />
      {prompt}
    </form>
  );
}

/**
 * Settings → My profile (`/erp/settings/profile`): the signed-in person's ERP
 * account (`GET /auth/me`: `getUser` names only id, email, name, photo and
 * status) and their employee record in this company
 * (`getMyEmployeeProfile`), whose contact fields they keep up to date
 * themselves (`updateMyEmployeeProfile`).
 */
export default function MyProfilePage() {
  useSettingFocus();
  const company = useErpCompany();
  const user = useMe();
  const employee = useErpResource('settings:my-employee', async (signal) =>
    readMyEmployee(await callErpFunction<unknown>('getMyEmployeeProfile', {}, signal)),
  );
  const u = user.data ?? null;
  const e = employee.data ?? null;
  const name = str(u?.['full_name']) || e?.fullName || 'You';
  const email = str(u?.['email']) || e?.email || '';
  const photo = e?.photoUrl || str(u?.['avatar_url']);
  const session = useErpBootstrap().data;
  const roles = sessionRoleNames(
    session?.roles,
    session?.role || str(u?.['role_type']) || str(u?.['base_role_type']),
  );
  const status = str(u?.['status']);

  return (
    <ErpPage
      size="default"
      icon={UserCircleIcon}
      eyebrow="Settings"
      title="My profile"
      description="Your account in this workspace and your employee record in this company."
      actions={
        <RefreshButton
          loading={user.loading || employee.loading}
          onClick={() => {
            user.reload();
            employee.reload();
          }}
        />
      }
    >
      <ErpStack>
        <SettingsSectionNav sections={SECTIONS} />
        {user.error && !u && (
          <LoadFailed
            title="Could not load your account"
            error={user.error}
            onRetry={user.reload}
          />
        )}
        <section
          aria-label="Your account"
          className="flex flex-wrap items-center gap-3 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)]"
        >
          {photo ? (
            <img
              src={photo}
              alt=""
              className="size-14 rounded-full border border-edge object-cover"
            />
          ) : (
            <span
              aria-hidden="true"
              className="grid size-14 place-items-center rounded-full border-2 border-[var(--eh)] bg-[var(--eh-soft)] text-[length:var(--fs-lg)] font-semibold text-[var(--eh-ink)]"
            >
              {u || e ? initialsOf(name, email) : ''}
            </span>
          )}
          <div className="min-w-0 flex-1">
            {u || e || (user.error && employee.error) ? (
              <>
                <p className={cn(chromeText.title, 'truncate text-ink')}>{name}</p>
                <p className={cn(chromeText.sm, 'truncate text-ink3')}>
                  {[email, e?.jobTitle, company?.name].filter(Boolean).join(' · ')}
                </p>
              </>
            ) : (
              <>
                <Skeleton className="mb-1 h-5 w-40" />
                <Skeleton className="h-4 w-56" />
              </>
            )}
          </div>
          {status && (
            <span
              className={cn(
                chromeText.xs,
                'inline-flex items-center gap-1 rounded-full bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)]',
              )}
            >
              <BadgeCheckIcon aria-hidden="true" className="size-3.5" />
              {humanize(status)}
            </span>
          )}
        </section>

        <ErpSection
          title="Contact details"
          domId="contact-details"
          className={cn(SETTINGS_COLUMN, 'scroll-mt-6')}
          landmark
        >
          {employee.error && employee.data === undefined ? (
            <LoadFailed
              bare
              title="Could not load your employee record"
              error={employee.error}
              onRetry={employee.reload}
            />
          ) : employee.data === undefined ? (
            <div
              className="grid gap-3 p-[var(--erp-panel-pad,0.75rem)] sm:grid-cols-2"
              role="status"
              aria-busy="true"
              aria-label="Loading your profile"
            >
              {SELF_SERVICE_FIELDS.map((f) => (
                <Skeleton key={f.key} className="h-12" />
              ))}
            </div>
          ) : e ? (
            <SelfServiceForm employee={e} />
          ) : (
            <EmptyState
              icon={<UserXIcon />}
              title="No employee record in this company"
              hint="Your sign-in is not linked to an employee here. HR links it; then your phone and emergency contact can be kept up to date on this page."
            />
          )}
        </ErpSection>
        <ErpSection
          title="Account details"
          description="Manage your sign-in through your LinearBits account. HR manages your employee record."
          domId="account-details"
          className={cn(SETTINGS_COLUMN, 'scroll-mt-6')}
          landmark
        >
          <dl className="m-0 divide-y divide-edge px-[var(--erp-panel-pad,0.75rem)] py-1">
            <FactRow label="Email" value={email || '—'} />
            <FactRow label="Mobile" value={str(u?.['mobile']) || '—'} />
            <FactRow label="Position" value={str(u?.['position']) || e?.jobTitle || '—'} />
            <FactRow label="Department" value={str(u?.['department_name']) || '—'} />
            <FactRow label="Hired" value={calendarDayLabel(u?.['hire_date'])} />
          </dl>
        </ErpSection>
        <KpiRow label="Account summary" busy={user.loading || employee.loading}>
          {u ? (
            <>
              <StatTile
                label={roles.length > 1 ? 'Roles' : 'Role'}
                value={roles.join(', ') || '—'}
                hint="In this company"
              />
              <StatTile label="Last sign-in" value={when(u['last_login_at'], 'datetime')} />
              <StatTile label="Member since" value={when(u['created_at'], 'date')} />
            </>
          ) : user.error ? null : (
            <>
              <StatTileSkeleton />
              <StatTileSkeleton />
              <StatTileSkeleton />
            </>
          )}
          {employee.data !== undefined || employee.error ? (
            <StatTile
              label="Employee number"
              value={e?.employeeNumber || '—'}
              hint={e?.badgeId ? `Badge ${e.badgeId}` : e ? 'No badge' : 'Not an employee here'}
            />
          ) : (
            <StatTileSkeleton />
          )}
        </KpiRow>
      </ErpStack>
    </ErpPage>
  );
}
