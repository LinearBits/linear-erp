import { useMemo } from 'react';
import { Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { pluralNoun } from '@erp/kit/actionRules';
import { useModuleTitle } from '@erp/components/registryContext';
import { entityNoun, humanize } from '@erp/kit/entity';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { MONO_CLS, SELECT_CLS } from './fieldKit';

/**
 * Cascading picker for live ERP module lifecycle actions (`erp-record-action`),
 * dynamically populated from the backend's registered lifecycle functions.
 */
export function LifecycleActionPicker({
  label,
  required,
  entityType,
  value,
  onValue,
}: {
  readonly label: string;
  readonly required: boolean;
  readonly entityType: string;
  readonly value: unknown;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useAutomationCatalog();
  const moduleTitle = useModuleTitle();
  const current = typeof value === 'string' ? value.trim() : '';
  const targetEntity = entityType.trim();

  const actions = useMemo(() => {
    if (!targetEntity) return [];
    return (catalog.data?.actions ?? []).filter(
      (a) => a.entityType.toLowerCase() === targetEntity.toLowerCase(),
    );
  }, [catalog.data?.actions, targetEntity]);

  if (catalog.error) {
    return (
      <Field
        label={label}
        required={required}
        hint="The action list did not load. Type the action, such as approve."
      >
        <TextInput
          className={MONO_CLS}
          value={current}
          placeholder="approve"
          onChange={(e) => onValue(e.target.value)}
        />
      </Field>
    );
  }

  const nouns = pluralNoun(entityNoun(targetEntity));
  const selected = actions.find((a) => a.action === current);
  const unknown = Boolean(current && targetEntity && catalog.data && !selected);

  return (
    <>
      <Field
        label={label}
        required={required}
        error={
          selected && !selected.moduleEnabled
            ? `The ${moduleTitle(selected.module)} app is turned off for this workspace.`
            : unknown
              ? `${humanize(current)} is not available for ${nouns}. Choose another action.`
              : undefined
        }
      >
        <select
          className={SELECT_CLS}
          value={current}
          disabled={!catalog.data || !targetEntity}
          onChange={(e) => onValue(e.target.value)}
        >
          <option value="">
            {!targetEntity
              ? 'Choose a record type first'
              : !catalog.data
                ? 'Loading actions…'
                : actions.length === 0
                  ? `No actions for ${nouns}`
                  : 'Choose an action'}
          </option>
          {unknown && <option value={current}>{humanize(current)}</option>}
          {actions.map((a) => (
            <option key={a.action} value={a.action}>
              {humanize(a.action)}
              {a.reason === 'required' ? ' (reason required)' : ''}
              {a.moduleEnabled ? '' : ' (app turned off)'}
            </option>
          ))}
        </select>
      </Field>
      {selected && (
        <Hint>
          {selected.function ? (
            <>
              Runs <code>{selected.function}</code>.{' '}
            </>
          ) : null}
          {selected.reason === 'required'
            ? 'This action needs a reason. Fill in Reason below.'
            : selected.reason === 'optional'
              ? 'You can add a reason below.'
              : null}
        </Hint>
      )}
    </>
  );
}
