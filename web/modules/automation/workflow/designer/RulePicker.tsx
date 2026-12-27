import { CopyIcon } from 'lucide-react';
import { Btn, Field, Hint, TextInput, useToast } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import { groupByModule, isCustomRule, isProcessRule, type LogicRule } from '../lib/logicCatalog';
import { fetchLogicCatalog, LOGIC_CATALOG_KEY } from '../lib/logicStudio';
import { MONO_CLS, SELECT_CLS } from './fieldKit';

/** The business rule a step decides with, chosen from the company's rule catalog. */
export function RulePicker({
  label,
  required,
  value,
  stepId,
  onValue,
}: {
  readonly label: string;
  readonly required: boolean;
  readonly value: unknown;
  readonly stepId?: string | undefined;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const toast = useToast();
  const key = typeof value === 'string' ? value.trim() : '';
  if (catalog.error)
    return (
      <Field
        label={label}
        required={required}
        hint="The rule catalog could not be loaded: enter the rule key."
      >
        <TextInput
          className={MONO_CLS}
          value={key}
          placeholder="sales.credit_check"
          onChange={(e) => onValue(e.target.value)}
        />
      </Field>
    );
  // A process runs through its own steps and waits: a step cannot decide it.
  const rules = (catalog.data ?? []).filter((r) => !isProcessRule(r));
  const rule = rules.find((r) => r.key === key);
  const process = catalog.data?.find((r) => r.key === key && isProcessRule(r));
  const unknown = Boolean(key && catalog.data && !rule);
  return (
    <>
      <Field
        label={label}
        required={required}
        error={
          process
            ? `${process.title} is a process: it runs through its own steps, so a step cannot decide it`
            : unknown
              ? 'Not a business rule of this company'
              : undefined
        }
      >
        <select
          className={SELECT_CLS}
          value={key}
          disabled={!catalog.data}
          onChange={(e) => onValue(e.target.value)}
        >
          <option value="">{catalog.data ? 'Choose a rule' : 'Loading rules…'}</option>
          {unknown && <option value={key}>{key}</option>}
          {groupByModule(rules).map((group) => (
            <optgroup
              key={group.module}
              label={group.module === 'custom' ? 'Custom tables' : group.module}
            >
              {group.rules.map((r) => (
                <option key={r.key} value={r.key}>
                  {r.title}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </Field>
      {rule && (
        <Hint>
          <span className="block">
            {rule.description || rule.title}{' '}
            {rule.published
              ? rule.hasUnpublishedChanges
                ? 'Uses this company’s published version (draft edits pending).'
                : 'Uses this company’s published version.'
              : isCustomRule(rule)
                ? 'Draft custom table — publish in Logic Studio before running live; test runs preview the draft.'
                : `Uses the ${rule.source === 'platform' ? 'LinearBits' : 'workspace'} default until this company publishes its own.`}
          </span>
          {rule.outputs.length > 0 && (
            <span className="block">
              Decides <code>{rule.outputs.join(', ')}</code>. Branch on it with a condition such as{' '}
              <code>{branchCondition(rule, stepId ?? 'this step')}</code>.
            </span>
          )}
          <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {rule.outputs.length > 0 && (
              <Btn
                size="xs"
                variant="quiet"
                icon={<CopyIcon aria-hidden="true" className="size-3" />}
                onClick={() => {
                  const snippet = branchCondition(rule, stepId ?? 'this step');
                  void writeTextToClipboard(snippet).then((ok) =>
                    ok
                      ? toast.push('Branch condition copied', 'success')
                      : toast.push('Copy the expression from the hint above', 'info'),
                  );
                }}
              >
                Copy branch condition
              </Btn>
            )}
            <ButtonLink to={ruleStudioPath(rule.key)}>Open in Logic Studio</ButtonLink>
          </span>
        </Hint>
      )}
    </>
  );
}

/** A condition on the rule's answer, on a yes/no output when it has one. */
export function branchCondition(rule: LogicRule, stepId: string): string {
  const types = rule.outputTypes ?? {};
  const field = rule.outputs.find((f) => types[f] === 'boolean') ?? rule.outputs[0] ?? 'result';
  const value = `node["${stepId}"].outputs.output.${field}`;
  switch (types[field]) {
    case 'boolean':
      return `{{ ${value} == true }}`;
    case 'number':
    case 'integer':
      return `{{ ${value} > 0 }}`;
    case 'string':
      return `{{ ${value} == "…" }}`;
    default:
      return `{{ ${value} != null }}`;
  }
}
