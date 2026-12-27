import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { ShieldPlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpRole } from '@erp/hooks/useErpSession';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { canGrantRole, roleLabel } from '../lib/roles';
import { resourceLabel } from '../lib/permissionAreas';
import {
  addedGrants,
  grantActions,
  grantFor,
  templateEntries,
  type GrantChange,
  type GrantIndex,
} from '../lib/permissionMatrix';
import { errorText } from '../lib/format';
import { areaCount, type RoleTemplate } from '../lib/roleTemplates';
import { DetailList } from '../components/DetailList';
import { GrantList } from '../components/GrantList';
import { PairWarning } from '../components/PairWarning';

const WITHHELD_SHOWN = 6;

function ChangeList({
  title,
  changes,
}: {
  readonly title: string;
  readonly changes: readonly GrantChange[];
}) {
  if (changes.length === 0) return null;
  return (
    <section className="flex flex-col gap-1.5">
      <h4 className={cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase')}>
        {`${title} · ${formatCount(changes.length)}`}
      </h4>
      <GrantList lines={changes} change="added" label={title} />
    </section>
  );
}

function CreateFromTemplate({
  template,
  onDone,
  onCancel,
  onDirtyChange,
}: {
  readonly template: RoleTemplate;
  readonly onDone: () => void;
  readonly onCancel: () => void;
  readonly onDirtyChange: (dirty: boolean) => void;
}) {
  const toast = useToast();
  const can = useErpCan();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [name, setName] = useState(template.name);
  const [description, setDescription] = useState(template.description);
  const [busy, setBusy] = useState(false);
  const [nameError, setNameError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const split = useMemo(() => templateEntries(template.raw, can), [template.raw, can]);
  const dirty = name !== template.name || description !== template.description;

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => () => onDirtyChange(false), [onDirtyChange]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim()) {
      setNameError('Give the role a name.');
      window.requestAnimationFrame(() => focusFirstInvalid(formRef.current));
      return;
    }
    setBusy(true);
    setNameError(null);
    setError(null);
    try {
      await callErpFunction('createCustomRole', {
        name: name.trim(),
        description: description.trim(),
        base_role_type: template.baseRole,
        permissions: split.entries,
      });
      invalidateErpResources('entity:Role');
      invalidateErpResources('access:matrix');
      invalidateErpResources('access:role');
      invalidateErpResources('access:assignments:custom-roles');
      toast.push(`${name.trim()} is ready to give to people`, 'success');
      onDirtyChange(false);
      onDone();
    } catch (err) {
      setError(errorText(err, 'Could not create the role.'));
    } finally {
      setBusy(false);
    }
  };

  const withheld = split.withheld
    .slice(0, WITHHELD_SHOWN)
    .map((e) => `${resourceLabel(e.resource)} (${e.action})`)
    .join(', ');

  return (
    <ErpStack
      as="form"
      tight
      ref={formRef}
      id={formId}
      onSubmit={(e) => void submit(e)}
      className="rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)] p-[var(--erp-panel-pad,0.75rem)]"
    >
      <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>New role from this template</h3>
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field label="Role name" required dense error={nameError}>
        <TextInput
          value={name}
          autoComplete="off"
          placeholder={`${template.name}, main store`}
          onChange={(e) => {
            setName(e.target.value);
            if (nameError) setNameError(null);
          }}
          autoFocus
        />
      </Field>
      <Field label="Description" dense>
        <TextInput
          value={description}
          autoComplete="off"
          placeholder="Who gets this role and what they do with it"
          onChange={(e) => setDescription(e.target.value)}
        />
      </Field>
      <p className={cn(chromeText.xs, 'text-ink2')}>
        {`Based on ${roleLabel(template.baseRole)}, with ${countOf(split.entries.length, 'permission')}.`}
        {split.withheld.length > 0 &&
          ` ${formatCount(split.withheld.length)} ${plural(split.withheld.length, 'is', 'are')} left out because your own role does not hold them: ${withheld}${split.withheld.length > WITHHELD_SHOWN ? '…' : ''}.`}
      </p>
      <PairWarning
        who="Whoever holds this role"
        question={{ base_role_type: template.baseRole, permissions: split.entries }}
      />
      <div className="flex flex-wrap justify-end gap-2">
        <Btn variant="ghost" size="sm" disabled={busy} onClick={onCancel}>
          Cancel
        </Btn>
        <Btn
          type="submit"
          variant="primary"
          size="sm"
          disabled={split.entries.length === 0}
          loading={busy}
          icon={<ShieldPlusIcon className="size-3.5" />}
        >
          Create the role
        </Btn>
      </div>
    </ErpStack>
  );
}

/**
 * A template's facts, what it adds to its base role, and everything it
 * grants. `onDirtyChange` reports a half-filled new role; `guard` asks before
 * Cancel drops it (the sheet around it guards its own close).
 */
export function RoleTemplateDetail({
  template,
  base,
  baseLoading,
  onDirtyChange,
  guard,
}: {
  readonly template: RoleTemplate;
  readonly base: GrantIndex | undefined;
  readonly baseLoading: boolean;
  readonly onDirtyChange: (dirty: boolean) => void;
  readonly guard: (leave: () => void) => void;
}) {
  const can = useErpCan();
  const callerRole = useErpRole();
  const [creating, setCreating] = useState(false);
  const stopCreating = () => {
    onDirtyChange(false);
    setCreating(false);
  };
  const added = useMemo(() => (base ? addedGrants(base, template.index) : null), [base, template]);
  const lines = useMemo(
    () =>
      [...template.index.keys()]
        .filter((k) => k !== '*')
        .map((resource) => ({
          resource,
          label: resourceLabel(resource),
          actions: grantActions(grantFor(template.index, resource)),
        }))
        .sort((a, b) => a.label.localeCompare(b.label)),
    [template],
  );
  const mayCreate =
    can('roles:create') && !!template.baseRole && canGrantRole(callerRole, template.baseRole);

  return (
    <ErpStack className={chromeText.sm}>
      {template.description && <p className="text-ink2">{template.description}</p>}
      <DetailList
        items={[
          {
            label: 'Based on',
            value: template.baseRole ? roleLabel(template.baseRole) : '',
          },
          { label: 'Area', value: humanize(template.category) },
          { label: 'Grants', value: countOf(areaCount(template.index), 'area') },
          {
            label: 'Used',
            value: template.usage === 1 ? 'Once' : `${formatCount(template.usage)} times`,
          },
        ]}
      />
      {mayCreate &&
        (creating ? (
          <CreateFromTemplate
            template={template}
            onDone={stopCreating}
            onCancel={() => guard(stopCreating)}
            onDirtyChange={onDirtyChange}
          />
        ) : (
          <Btn
            variant="primary"
            size="sm"
            className="self-start"
            icon={<ShieldPlusIcon className="size-3.5" />}
            onClick={() => setCreating(true)}
          >
            Create a role from this template
          </Btn>
        ))}
      {template.baseRole && (
        <ErpStack as="section" tight>
          <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>
            {`On top of ${roleLabel(template.baseRole)}`}
          </h3>
          <p className="text-ink3">
            {`A role made from this keeps everything ${roleLabel(template.baseRole)} allows. To take something away, open the role once it is made.`}
          </p>
          {baseLoading && !added ? (
            <Skeleton className="h-16 w-full" />
          ) : !added ? (
            <p className="text-ink3">The base role’s grants could not be read.</p>
          ) : added.length === 0 ? (
            <p className="text-ink3">It adds nothing to its base role.</p>
          ) : (
            <ChangeList title="Adds" changes={added} />
          )}
        </ErpStack>
      )}
      <section className="flex flex-col gap-1.5">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Everything it grants</h3>
        <GrantList lines={lines} label="Everything it grants" />
      </section>
    </ErpStack>
  );
}
