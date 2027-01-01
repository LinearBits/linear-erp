import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { UserPlusIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  DialogTemplateRail,
  Field,
  focusRing,
  INPUT_CLS,
  QuickFillChips,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpRole } from '@erp/hooks/useErpSession';
import { useOwnBranches } from '@erp/hooks/useRoleView';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { managesEveryCompany } from '../lib/roles';
import { refreshAssignments } from '../lib/assignmentActions';
import { endOfDay, errorText } from '../lib/format';
import {
  missingBranches,
  roleGrant,
  sameList,
  useRoleChoices,
  type RoleChoice,
} from '../lib/roleChoices';
import { PairWarning } from '../components/PairWarning';
import { BranchesField } from '../components/RoleChecklist';
import { INVITE_ROLE_PRESETS, toInviteTemplateRailItems } from './invitePresets';

export interface PersonOption {
  readonly id: string;
  readonly email: string;
  readonly full_name?: string;
}

const optionLabel = (role: RoleChoice) => `${role.label}: ${role.hint}`;

/**
 * Gives one person a role in this company (`assignUserRole`), beside the ones
 * they have, for every branch or some, and optionally until a day. `forPerson`
 * is somebody already chosen.
 */
export function AssignRoleSheet({
  open,
  onClose,
  companyId,
  forPerson,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly companyId: string;
  readonly forPerson?: PersonOption | undefined;
}) {
  const toast = useToast();
  const formId = useId();
  const roleRef = useRef<HTMLSelectElement>(null);
  const callerRole = useErpRole();
  const choices = useRoleChoices(open, callerRole);
  const ownBranches = useOwnBranches();
  const [search, setSearch] = useState('');
  const [person, setPerson] = useState<PersonOption | null>(null);
  const [role, setRole] = useState('');
  const [presetId, setPresetId] = useState<string | null>(null);
  const [branches, setBranches] = useState<readonly string[]>([]);
  const availablePresets = useMemo(
    () => INVITE_ROLE_PRESETS.filter((p) => Boolean(choices.find(p.roleKey))),
    [choices],
  );
  const railItems = useMemo(() => toInviteTemplateRailItems(availablePresets), [availablePresets]);
  const [ends, setEnds] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setSearch('');
    setPerson(null);
    setRole('');
    setPresetId(null);
    setBranches(ownBranches);
    setEnds('');
    setError(null);
  }, [open, ownBranches]);

  const q = search.trim();
  // The workspace owner picks from every company's members, so someone who
  // works in one company can be given a role in this one.
  const acrossCompanies = managesEveryCompany(callerRole);
  const people = useErpResource(
    open && !forPerson && q.length >= 2
      ? `access:assignments:pick:${acrossCompanies ? 'all' : companyId}:${q}`
      : null,
    (signal) =>
      callErpFunction<{ readonly items?: readonly PersonOption[] | null } | null>(
        'getUsers',
        acrossCompanies
          ? { across_companies: true, query: q, page: 1, size: 8 }
          : { company_id: companyId, query: q, page: 1, size: 8 },
        signal,
      ),
  );
  const chosen = choices.find(role) ?? choices.builtIn.at(-1);
  const target = forPerson ?? person;
  const dirty =
    open && (person !== null || ends !== '' || role !== '' || !sameList(branches, ownBranches));
  const { guard, prompt } = useUnsavedChanges(dirty);
  const close = () => guard(onClose);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!target) {
      setError('Choose the person first.');
      return;
    }
    if (!chosen) return;
    const missing = missingBranches([chosen], branches);
    if (missing) {
      setError(missing);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('assignUserRole', {
        user_id: target.id,
        ...roleGrant(chosen),
        company_id: companyId,
        warehouse_ids: branches,
        ...(ends ? { expires_at: endOfDay(ends) } : {}),
      });
      refreshAssignments();
      toast.push(`${target.full_name?.trim() || target.email} now has ${chosen.label}`, 'success');
      onClose();
    } catch (err) {
      setError(errorText(err, 'Could not give this role.'));
    } finally {
      setBusy(false);
    }
  };

  const options = people.data?.items ?? [];
  return (
    <Sheet
      size="lg"
      open={open}
      onClose={busy ? () => undefined : close}
      title={forPerson ? 'Add a role' : 'Give someone a role'}
      subtitle="In this company, beside the roles they already have. What each role allows adds up."
      defaultSideRailOpen={railItems.length > 0}
      sideRailCount={railItems.length}
      sideRail={
        railItems.length > 0 ? (
          <DialogTemplateRail
            title="Role templates"
            items={railItems}
            activeId={presetId}
            searchPlaceholder="Search Admin, Cashier, Staff…"
            onSelect={(item) => {
              const p = availablePresets.find((x) => x.id === item.id);
              if (!p) return;
              setPresetId(p.id);
              setRole(p.roleKey);
            }}
          />
        ) : undefined
      }
      footer={
        <>
          <DialogShortcutHint label="to assign" className="me-auto" />
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn
            type="submit"
            form={formId}
            variant="primary"
            disabled={!target || !chosen}
            loading={busy}
            icon={<UserPlusIcon className="size-3.5" />}
          >
            Give the role
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        {target ? (
          <div className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] px-3 py-2">
            <span className="min-w-0">
              <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                {target.full_name?.trim() || target.email}
              </span>
              <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{target.email}</span>
            </span>
            {!forPerson && (
              <Btn size="xs" variant="quiet" onClick={() => setPerson(null)}>
                Change
              </Btn>
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-1">
            <Field
              label="Person"
              required
              hint={
                acrossCompanies
                  ? 'Anyone in the workspace, by name or email; at least two letters.'
                  : 'Search by name or email; at least two letters.'
              }
            >
              <TextInput
                type="search"
                autoComplete="off"
                autoFocus
                value={search}
                placeholder="Search people"
                onChange={(e) => setSearch(e.target.value)}
              />
            </Field>
            {q.length >= 2 && (
              <ul
                aria-label="Matching people"
                className="max-h-56 divide-y divide-edge overflow-y-auto rounded-[var(--radius)] border border-edge"
              >
                {people.loading && options.length === 0 && (
                  <li className={cn(chromeText.xs, 'px-3 py-2 text-ink3')}>
                    <span role="status">Searching…</span>
                  </li>
                )}
                {people.error && !people.loading && (
                  <li className={cn(chromeText.xs, 'flex items-center gap-2 px-3 py-2 text-bad')}>
                    <span role="alert" className="min-w-0 flex-1">
                      {`Could not search people. ${people.error}`}
                    </span>
                    <Btn size="xs" variant="quiet" onClick={people.reload}>
                      Try again
                    </Btn>
                  </li>
                )}
                {!people.loading && !people.error && options.length === 0 && (
                  <li className={cn(chromeText.xs, 'px-3 py-2 text-ink3')}>
                    No one matches. Invite them from People first.
                  </li>
                )}
                {options.map((p) => (
                  <li key={p.id}>
                    <button
                      tabIndex={0}
                      type="button"
                      onClick={() => {
                        setPerson(p);
                        window.requestAnimationFrame(() => roleRef.current?.focus());
                      }}
                      className={cn(
                        focusRing,
                        'flex min-h-8 w-full flex-col px-3 py-1.5 text-start hover:bg-[var(--eh-soft)]',
                      )}
                    >
                      <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                        {p.full_name?.trim() || p.email.split('@')[0]}
                      </span>
                      <span className={cn(chromeText.xs, 'text-ink3')}>{p.email}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
        <Field
          label="Role"
          required
          hint={
            choices.builtIn.length === 0
              ? 'Your role cannot give anyone a role.'
              : 'You can give roles below your own.'
          }
        >
          <select
            ref={roleRef}
            className={cn(INPUT_CLS, 'erp-select')}
            value={chosen?.key ?? ''}
            onChange={(e) => setRole(e.target.value)}
          >
            <optgroup label="Built-in roles">
              {choices.builtIn.map((r) => (
                <option key={r.key} value={r.key}>
                  {optionLabel(r)}
                </option>
              ))}
            </optgroup>
            {choices.custom.length > 0 && (
              <optgroup label="Custom roles">
                {choices.custom.map((r) => (
                  <option key={r.key} value={r.key}>
                    {optionLabel(r)}
                  </option>
                ))}
              </optgroup>
            )}
          </select>
        </Field>
        {choices.customError && (
          <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
            {`Custom roles could not load. ${choices.customError}`}
          </p>
        )}
        <PairWarning
          who="They"
          question={
            open && target && chosen ? { user_id: target.id, roles: [roleGrant(chosen)] } : null
          }
        />
        <BranchesField
          picked={branches}
          needed={chosen?.needsBranches ?? false}
          disabled={busy}
          onChange={setBranches}
        />
        <Field
          label="Ends on"
          hint="Leave empty for a role that does not end."
          quickFill={
            <QuickFillChips
              label="Role duration presets"
              activeValue={ends}
              onPick={setEnds}
              options={[
                ...[30, 90, 365].map((days) => {
                  const d = new Date();
                  d.setDate(d.getDate() + days);
                  const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
                  return { label: days === 365 ? '+1y' : `+${days}d`, value: iso };
                }),
                { label: 'Never', value: '' },
              ]}
            />
          }
        >
          <TextInput type="date" value={ends} onChange={(e) => setEnds(e.target.value)} />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
