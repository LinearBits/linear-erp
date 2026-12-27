import { useMemo, useState } from 'react';
import { Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { useModuleTitle } from '@erp/components/registryContext';
import { entityNoun, humanize } from '@erp/kit/entity';
import { useAutomationCatalog, type CatalogEntity } from '../lib/automationCatalog';
import { SELECT_CLS } from './fieldKit';

export type EntityCapability = 'read' | 'create' | 'update' | 'delete' | 'action' | 'any';

const plainName = (type: string) => humanize(entityNoun(type));

function supports(
  entity: CatalogEntity,
  cap: EntityCapability,
  actionEntities: Set<string>,
): boolean {
  switch (cap) {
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
 * Dynamic, searchable picker for ERP entity types powered by the live
 * tenant-scoped Automation Catalog. Respects write capabilities and flags
 * entities whose owning module is disabled.
 */
export function EntityTypePicker({
  label,
  required,
  value,
  capability = 'any',
  allowEmpty = false,
  emptyLabel = 'Any record',
  placeholder = 'Invoice',
  hint,
  onValue,
}: {
  readonly label: string;
  readonly required?: boolean | undefined;
  readonly value: unknown;
  readonly capability?: EntityCapability | undefined;
  readonly allowEmpty?: boolean | undefined;
  readonly emptyLabel?: string | undefined;
  readonly placeholder?: string | undefined;
  readonly hint?: string | undefined;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useAutomationCatalog();
  const [search, setSearch] = useState('');
  const current = typeof value === 'string' ? value.trim() : '';

  const moduleTitle = useModuleTitle();
  const actionEntities = useMemo(() => {
    const set = new Set<string>();
    for (const act of catalog.data?.actions ?? []) set.add(act.entityType);
    return set;
  }, [catalog.data?.actions]);

  const matching = useMemo(() => {
    const list = (catalog.data?.entities ?? []).filter((e) =>
      supports(e, capability, actionEntities),
    );
    const q = search.trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (e) =>
        e.type === current ||
        `${e.type} ${plainName(e.type)} ${moduleTitle(e.module)}`.toLowerCase().includes(q),
    );
  }, [catalog.data?.entities, capability, actionEntities, search, current, moduleTitle]);

  const grouped = useMemo(() => {
    const map = new Map<string, CatalogEntity[]>();
    for (const e of matching) {
      const mod = e.module || 'system';
      const bucket = map.get(mod) ?? [];
      bucket.push(e);
      map.set(mod, bucket);
    }
    return [...map.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [matching]);

  if (catalog.error) {
    return (
      <Field label={label} required={Boolean(required)} hint={hint}>
        <TextInput
          value={current}
          placeholder={placeholder}
          onChange={(e) => onValue(e.target.value)}
        />
      </Field>
    );
  }

  const all = catalog.data?.entities ?? [];
  const selected = all.find((e) => e.type === current);
  const unknown = Boolean(current && catalog.data && !selected);

  return (
    <>
      {all.length > 12 && (
        <Field label={`Filter ${label.toLowerCase()}`} dense>
          <TextInput
            value={search}
            placeholder="Search by record type or app…"
            onChange={(e) => setSearch(e.target.value)}
          />
        </Field>
      )}
      <Field
        label={label}
        required={Boolean(required)}
        hint={hint}
        error={
          selected && !selected.moduleEnabled
            ? `The ${moduleTitle(selected.module)} app is turned off for this workspace.`
            : unknown
              ? `${plainName(current)} records are not available here. Choose another record type.`
              : undefined
        }
      >
        <select
          className={SELECT_CLS}
          value={current}
          disabled={!catalog.data}
          onChange={(e) => onValue(e.target.value)}
        >
          <option value="">
            {!catalog.data
              ? 'Loading record types…'
              : allowEmpty
                ? emptyLabel
                : 'Choose a record type'}
          </option>
          {unknown && <option value={current}>{plainName(current)}</option>}
          {grouped.map(([mod, entities]) => (
            <optgroup key={mod} label={moduleTitle(mod)}>
              {entities.map((e) => (
                <option key={e.type} value={e.type}>
                  {plainName(e.type)}
                  {e.moduleEnabled ? '' : ' (app turned off)'}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </Field>
      {selected && !selected.moduleEnabled && (
        <Hint>
          Turn on the {moduleTitle(selected.module)} app before you publish this workflow.
        </Hint>
      )}
    </>
  );
}
