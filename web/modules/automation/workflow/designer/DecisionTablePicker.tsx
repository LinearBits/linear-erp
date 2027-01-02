import { useMemo } from 'react';
import { Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { newRulePath, ruleStudioPath } from '@erp/components/automationIndex';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { humanize } from '@erp/kit/entity';
import { formatList } from '@erp/kit/format';
import { ChoicePicker } from '../components/ChoicePicker';
import { isHookRule, OWN_TABLES_TITLE } from '../lib/logicCatalog';
import {
  DECISION_TABLES_ALL_KEY,
  fetchCompanyDecisionTables,
  type CompanyDecisionTableSummary,
  type DecisionTableColumn,
} from '../lib/logicStudio';
import { ConditionForDevelopers } from './ConditionForDevelopers';
import { MONO_CLS } from './fieldKit';

/** Names of tables that are not stored in this company, only used inside a rule. */
const NOT_STORED = /^(draft:|rev:|tpl:)|^(platform-default|tenant-default|template-table)$/;

export function tableBranchCondition(table: CompanyDecisionTableSummary, stepId: string): string {
  const field = table.outputs[0]?.field ?? 'result';
  return `{{ node["${stepId}"].outputs.output.${field} != null }}`;
}

const columnNames = (columns: readonly DecisionTableColumn[]): string =>
  formatList(columns.map(({ field, name }) => (name && name !== field ? name : humanize(field))));

function publishedWords({ published, hasUnpublishedChanges }: CompanyDecisionTableSummary): string {
  if (!published) {
    return 'It is not published. A test run tries it as it is; publish it before you turn the workflow on.';
  }
  return hasUnpublishedChanges
    ? 'The published version answers. What you changed since is not published.'
    : 'The published version answers.';
}

/** Why a step cannot ask the chosen table; undefined when it can. */
function problemWith(
  id: string,
  table: CompanyDecisionTableSummary | undefined,
): string | undefined {
  if (NOT_STORED.test(id)) return 'This step names no table of yours. Choose one.';
  if (!table) return 'This table is no longer there. Choose another one.';
  return isHookRule(table.logicKey)
    ? `The ERP asks “${table.name}” by itself, so a step cannot. Choose another one.`
    : undefined;
}

/**
 * The table a step asks: one of the company's own, or one it changed in a
 * standard rule. The table of a rule that stands before a record or an action
 * is not offered: the ERP asks it by itself.
 */
export function DecisionTablePicker({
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
  const tables = useErpResource(DECISION_TABLES_ALL_KEY, fetchCompanyDecisionTables);
  const access = useAutomationAccess();
  const id = typeof value === 'string' ? value.trim() : '';
  const choices = useMemo(
    () =>
      (tables.data ?? [])
        .filter((table) => !isHookRule(table.logicKey))
        .map((table) => ({
          value: table.id,
          label: table.name,
          group: table.isCustom ? OWN_TABLES_TITLE : 'Standard rules you changed',
          note: table.published ? undefined : 'not published',
        }))
        .sort(
          (a, b) =>
            Number(b.group === OWN_TABLES_TITLE) - Number(a.group === OWN_TABLES_TITLE) ||
            a.label.localeCompare(b.label),
        ),
    [tables.data],
  );

  if (tables.error && !tables.data)
    return (
      <>
        <Field label={label} required={required} hint="Until the list loads, type the table’s id.">
          <TextInput className={MONO_CLS} value={id} onChange={(e) => onValue(e.target.value)} />
        </Field>
        <LoadFailed quiet what="the decision tables" error={tables.error} onRetry={tables.reload} />
      </>
    );

  const table = tables.data?.find((each) => each.id === id);
  const problem = id && tables.data ? problemWith(id, table) : undefined;
  const none = tables.data !== undefined && choices.length === 0;

  return (
    <>
      <Field label={label} required={required} error={problem}>
        <ChoicePicker
          label={label}
          placeholder={
            !tables.data
              ? 'Loading the tables…'
              : none
                ? 'You have no tables yet'
                : 'Search and choose'
          }
          value={id}
          unknownLabel={table?.name}
          choices={choices}
          disabled={!tables.data || none}
          onChange={onValue}
        />
      </Field>
      {none && (
        <Hint>
          <span className="block">
            A table of your own answers what a workflow asks it, such as which carrier takes a
            parcel. The standard rules are under “Ask a business rule”.
          </span>
          {access.editRules && (
            <span className="mt-1.5 block">
              <ButtonLink to={newRulePath('custom')}>Add a table</ButtonLink>
            </span>
          )}
        </Hint>
      )}
      {table && !problem && (
        <>
          <Hint>
            <span className="block">{`${table.description} ${publishedWords(table)}`.trim()}</span>
            {table.inputs.length > 0 && (
              <span className="mt-1 block">{`It looks at: ${columnNames(table.inputs)}.`}</span>
            )}
            {table.outputs.length > 0 && (
              <span className="mt-1 block">
                {`It answers: ${columnNames(table.outputs)}. Later steps can use that.`}
              </span>
            )}
            {access.rules && (
              <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
                <LogicFlowButton target={{ kind: 'table', id: table.id, title: table.name }}>
                  View decision tree
                </LogicFlowButton>
                <ButtonLink size="xs" variant="quiet" to={ruleStudioPath(table.logicKey)}>
                  Open the table
                </ButtonLink>
              </span>
            )}
          </Hint>
          {table.outputs.length > 0 && (
            <ConditionForDevelopers condition={tableBranchCondition(table, stepId)} />
          )}
        </>
      )}
    </>
  );
}
