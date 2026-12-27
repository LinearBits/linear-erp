import { useMemo } from 'react';
import { Field, TextInput } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { useModuleTitle } from '@erp/components/registryContext';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, startCase } from '@erp/kit/entity';
import { useAutomationCatalog, type CatalogEntity } from '../lib/automationCatalog';
import { ChoicePicker } from '../components/ChoicePicker';

export type EntityCapability = 'start' | 'read' | 'create' | 'update' | 'delete' | 'action' | 'any';

const plainName = (type: string) => startCase(entityNoun(type));

function supports(
  entity: CatalogEntity,
  cap: EntityCapability,
  actionEntities: ReadonlySet<string>,
): boolean {
  switch (cap) {
    case 'start':
      return entity.readable || entity.announced === true;
    case 'create':
      return entity.creatable;
    case 'update':
      return entity.updatable;
    case 'delete':
      return entity.deletable;
    case 'action':
      return actionEntities.has(entity.type);
    case 'read':
    case 'any':
      return entity.readable;
  }
}

/**
 * Picks a kind of record by its name, grouped by app. Only the kinds that can
 * do what the step does are offered; the ones of apps that are turned off
 * stand last and say so.
 */
export function EntityTypePicker({
  label,
  required,
  value,
  capability = 'any',
  allowEmpty = false,
  emptyLabel = 'Any record',
  hint,
  onValue,
}: {
  readonly label: string;
  readonly required?: boolean | undefined;
  readonly value: unknown;
  readonly capability?: EntityCapability | undefined;
  readonly allowEmpty?: boolean | undefined;
  readonly emptyLabel?: string | undefined;
  readonly hint?: string | undefined;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useAutomationCatalog();
  const moduleTitle = useModuleTitle();
  const current = typeof value === 'string' ? value.trim() : '';

  const choices = useMemo(() => {
    const withActions = new Set((catalog.data?.actions ?? []).map((action) => action.entityType));
    return (catalog.data?.entities ?? [])
      .filter((entity) => supports(entity, capability, withActions))
      .map((entity) => ({
        value: entity.type,
        label: plainName(entity.type),
        group: moduleTitle(entity.module || 'system'),
        note: entity.moduleEnabled ? undefined : 'app turned off',
      }))
      .sort(
        (a, b) =>
          Number(Boolean(a.note)) - Number(Boolean(b.note)) ||
          a.group.localeCompare(b.group) ||
          a.label.localeCompare(b.label),
      );
  }, [catalog.data?.actions, catalog.data?.entities, capability, moduleTitle]);

  if (catalog.error && !catalog.data) {
    return (
      <>
        <Field
          label={label}
          required={Boolean(required)}
          hint="Until the list loads, type the stored name, such as SalesOrder."
        >
          <TextInput
            value={current}
            placeholder={allowEmpty ? emptyLabel : 'SalesOrder'}
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
        <LoadFailed quiet what="the kinds of records" onRetry={catalog.reload} />
      </>
    );
  }

  const selected = catalog.data?.entities.find((entity) => entity.type === current);
  const unknown = Boolean(current && catalog.data && !selected);
  const app = selected && moduleTitle(selected.module);

  return (
    <Field
      label={label}
      required={Boolean(required)}
      hint={hint}
      error={
        selected && !selected.moduleEnabled
          ? `The ${app} app is turned off for this workspace. Turn it on before you publish.`
          : unknown
            ? `There are no ${pluralNoun(entityNoun(current))} here. Choose another kind of record.`
            : undefined
      }
    >
      <ChoicePicker
        label={label}
        placeholder={
          !catalog.data
            ? 'Loading the kinds of records…'
            : allowEmpty
              ? emptyLabel
              : 'Search and choose'
        }
        value={current}
        unknownLabel={plainName(current)}
        choices={choices}
        disabled={!catalog.data}
        clearable={allowEmpty}
        onChange={onValue}
      />
    </Field>
  );
}
