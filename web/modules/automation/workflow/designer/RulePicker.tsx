import { useMemo } from 'react';
import { Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { useModuleTitle } from '@erp/components/registryContext';
import { formatList } from '@erp/kit/format';
import { ChoicePicker } from '../components/ChoicePicker';
import {
  groupByApp,
  isCustomRule,
  isHookRule,
  isProcessRule,
  type LogicRule,
} from '../lib/logicCatalog';
import { fetchLogicCatalog, LOGIC_CATALOG_KEY } from '../lib/logicStudio';
import { hasUnpublishedWork, ruleRuns } from '../lib/ruleStanding';
import { ConditionForDevelopers } from './ConditionForDevelopers';
import { MONO_CLS } from './fieldKit';

/** Which version answers when a workflow asks the rule. */
function versionWords(rule: LogicRule): string {
  const newer = hasUnpublishedWork(rule);
  switch (ruleRuns(rule)) {
    case 'own':
      return newer
        ? 'Your published version answers. What you changed since is not published.'
        : 'Your version answers.';
    case 'workspace':
      return 'The version your workspace set for all its companies answers.';
    case 'erp':
      return newer
        ? 'The standard version answers until you publish yours.'
        : 'The standard version answers.';
    case 'nothing':
      return isCustomRule(rule)
        ? 'It is not published. A test run tries it as it is; publish it before you turn the workflow on.'
        : 'Nothing answers yet.';
  }
}

/** Why a step cannot ask the chosen rule; undefined when it can. */
function problemWith(key: string, rule: LogicRule | undefined): string | undefined {
  const name = rule ? `“${rule.title}”` : 'this rule';
  if (isHookRule(key)) {
    return `The ERP asks ${name} by itself, so a step cannot. Choose another one.`;
  }
  if (!rule) return 'This rule is no longer there. Choose another one.';
  return isProcessRule(rule)
    ? `${name} works in steps of its own and waits in between, so a step cannot ask it.`
    : undefined;
}

/**
 * The business rule a step asks, by its name and app. A rule that stands
 * before a record or an action is not offered: the ERP asks it by itself.
 */
export function RulePicker({
  label,
  required,
  value,
  stepId = 'this step',
  onValue,
}: {
  readonly label: string;
  readonly required: boolean;
  readonly value: unknown;
  readonly stepId?: string | undefined;
  readonly onValue: (value: string) => void;
}) {
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const access = useAutomationAccess();
  const moduleTitle = useModuleTitle();
  const key = typeof value === 'string' ? value.trim() : '';
  const choices = useMemo(
    () =>
      groupByApp(
        (catalog.data ?? []).filter((rule) => !isHookRule(rule) && !isProcessRule(rule)),
        moduleTitle,
      ).flatMap(({ title, rules }) =>
        rules.map((rule) => ({
          value: rule.key,
          label: rule.title,
          group: title,
          note: ruleRuns(rule) === 'nothing' ? 'not published' : undefined,
        })),
      ),
    [catalog.data, moduleTitle],
  );

  if (catalog.error && !catalog.data)
    return (
      <>
        <Field
          label={label}
          required={required}
          hint="Until the list loads, type the key of the rule."
        >
          <TextInput
            className={MONO_CLS}
            value={key}
            placeholder="sales.credit_check"
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
        <LoadFailed
          quiet
          what="the business rules"
          error={catalog.error}
          onRetry={catalog.reload}
        />
      </>
    );

  const rule = catalog.data?.find((each) => each.key === key);
  const problem = key && catalog.data ? problemWith(key, rule) : undefined;
  const answers = rule?.outputFields?.map((field) => field.label) ?? [];

  return (
    <>
      <Field label={label} required={required} error={problem}>
        <ChoicePicker
          label={label}
          placeholder={catalog.data ? 'Search and choose' : 'Loading the rules…'}
          value={key}
          unknownLabel={rule?.title}
          choices={choices}
          disabled={!catalog.data}
          onChange={onValue}
        />
      </Field>
      {rule && !problem && (
        <>
          <Hint>
            <span className="block">{`${rule.description} ${versionWords(rule)}`.trim()}</span>
            {answers.length > 0 && (
              <span className="mt-1 block">
                {`It answers: ${formatList(answers)}. Later steps can use that.`}
              </span>
            )}
            {access.rules && (
              <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
                <LogicFlowButton target={{ kind: 'rule', id: rule.key, title: rule.title }}>
                  View logic flow
                </LogicFlowButton>
                <ButtonLink size="xs" variant="quiet" to={ruleStudioPath(rule.key)}>
                  Open the rule
                </ButtonLink>
              </span>
            )}
          </Hint>
          {rule.outputs.length > 0 && (
            <ConditionForDevelopers condition={branchCondition(rule, stepId)} />
          )}
        </>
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
