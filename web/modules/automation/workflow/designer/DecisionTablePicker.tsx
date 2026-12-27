import { useMemo, useState } from 'react';
import { CopyIcon, SparklesIcon } from 'lucide-react';
import { Btn, Chip, Field, Hint, TextInput, useToast } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { erpModulePath } from '@erp/erpPaths';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import {
  DECISION_TABLES_ALL_KEY,
  fetchCompanyDecisionTables,
  type CompanyDecisionTableSummary,
} from '../lib/logicStudio';
import { MONO_CLS, SELECT_CLS } from './fieldKit';

const RESOLVED_REF_RE = /^(draft:|rev:|tpl:)/;
const SYNTHETIC_IDS = new Set(['platform-default', 'tenant-default', 'template-table']);

export function tableBranchCondition(table: CompanyDecisionTableSummary, stepId: string): string {
  const field = table.outputs[0]?.field ?? 'result';
  return `{{ node["${stepId}"].outputs.output.${field} != null }}`;
}

export function sampleTableInput(table: CompanyDecisionTableSummary): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const col of table.inputs) out[col.field] = '';
  return out;
}

function tableOptionLabel(table: CompanyDecisionTableSummary): string {
  const status = !table.published
    ? 'Draft'
    : table.hasUnpublishedChanges
      ? 'Published · edits pending'
      : 'Published';
  return `${table.name} (${status})`;
}

/**
 * Searchable picker for stored company decision tables (custom tables and
 * customized ERP rule tables) with publication status, schema hints, sample
 * input autofill, and branch condition copy.
 */
export function DecisionTablePicker({
  label,
  required,
  value,
  stepId,
  onValue,
  onFillSample,
}: {
  readonly label: string;
  readonly required: boolean;
  readonly value: unknown;
  readonly stepId?: string | undefined;
  readonly onValue: (value: string) => void;
  readonly onFillSample?: ((sample: Record<string, unknown>) => void) | undefined;
}) {
  const toast = useToast();
  const tables = useErpResource(DECISION_TABLES_ALL_KEY, fetchCompanyDecisionTables);
  const [search, setSearch] = useState('');
  const tableId = typeof value === 'string' ? value.trim() : '';

  const filtered = useMemo(() => {
    const list = tables.data ?? [];
    const q = search.trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (t) =>
        t.id === tableId || `${t.name} ${t.logicKey} ${t.description}`.toLowerCase().includes(q),
    );
  }, [tables.data, search, tableId]);

  const customTables = useMemo(() => filtered.filter((t) => t.isCustom), [filtered]);
  const erpTables = useMemo(() => filtered.filter((t) => !t.isCustom), [filtered]);

  if (tables.error) {
    return (
      <Field
        label={label}
        required={required}
        hint="Decision tables could not be loaded: enter a stored decision table ID."
      >
        <TextInput
          className={MONO_CLS}
          value={tableId}
          placeholder="Decision table UUID"
          onChange={(e) => onValue(e.target.value)}
        />
      </Field>
    );
  }

  const all = tables.data ?? [];
  const selected = all.find((t) => t.id === tableId);
  const invalidRef =
    tableId !== '' && (RESOLVED_REF_RE.test(tableId) || SYNTHETIC_IDS.has(tableId));
  const missing = Boolean(tableId && tables.data && !selected && !invalidRef);
  const conditionSnippet = selected ? tableBranchCondition(selected, stepId ?? 'this_step') : '';

  const copyCondition = () => {
    if (!conditionSnippet) return;
    void writeTextToClipboard(conditionSnippet).then((ok) =>
      ok
        ? toast.push('Branch condition copied', 'success')
        : toast.push('Copy the expression from the hint below', 'info'),
    );
  };

  return (
    <>
      {all.length > 6 && (
        <Field label="Filter tables" dense>
          <TextInput
            value={search}
            placeholder="Search by table name or key…"
            onChange={(e) => setSearch(e.target.value)}
          />
        </Field>
      )}
      <Field
        label={label}
        required={required}
        error={
          invalidRef
            ? 'Select a stored decision table rather than a template placeholder or internal ref.'
            : missing
              ? 'This decision table was not found in this company.'
              : undefined
        }
      >
        <select
          className={SELECT_CLS}
          value={tableId}
          disabled={!tables.data}
          onChange={(e) => onValue(e.target.value)}
        >
          <option value="">
            {!tables.data
              ? 'Loading decision tables…'
              : all.length === 0
                ? 'No stored decision tables yet'
                : 'Choose a decision table'}
          </option>
          {(missing || invalidRef) && <option value={tableId}>{tableId}</option>}
          {customTables.length > 0 && (
            <optgroup label="Custom tables">
              {customTables.map((t) => (
                <option key={t.id} value={t.id}>
                  {tableOptionLabel(t)}
                </option>
              ))}
            </optgroup>
          )}
          {erpTables.length > 0 && (
            <optgroup label="ERP business rules">
              {erpTables.map((t) => (
                <option key={t.id} value={t.id}>
                  {tableOptionLabel(t)}
                </option>
              ))}
            </optgroup>
          )}
        </select>
      </Field>
      {tables.data && all.length === 0 && (
        <Hint>
          <span className="block">
            No custom or company decision tables exist yet. Create and publish one in Logic Studio,
            or use &quot;Run business rule&quot; for built-in ERP defaults.
          </span>
          <ButtonLink to={erpModulePath('workflow', 'logic-studio')}>Open Logic Studio</ButtonLink>
        </Hint>
      )}
      {selected && (
        <Hint>
          <span className="mb-1 flex flex-wrap items-center gap-1.5">
            <Chip tone={selected.published ? 'good' : 'warn'} icon={null}>
              {selected.published ? 'Published' : 'Draft only'}
            </Chip>
            {selected.isCustom && (
              <Chip tone="accent" icon={null}>
                Custom
              </Chip>
            )}
            <code className="text-[12px]">{selected.logicKey}</code>
          </span>
          {!selected.published && (
            <span className="block text-warn">
              Publish in Logic Studio before running this workflow live. Test runs preview the draft
              automatically.
            </span>
          )}
          {selected.published && selected.hasUnpublishedChanges && (
            <span className="block">
              Has unpublished draft edits — live runs evaluate the published snapshot.
            </span>
          )}
          {selected.inputs.length > 0 && (
            <span className="block">
              Inputs: <code>{selected.inputs.map((c) => c.field).join(', ')}</code>
            </span>
          )}
          {selected.outputs.length > 0 && (
            <span className="block">
              Outputs: <code>{selected.outputs.map((c) => c.field).join(', ')}</code>. Branch with{' '}
              <code>{conditionSnippet}</code>.
            </span>
          )}
          <span className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {onFillSample && selected.inputs.length > 0 && (
              <Btn
                size="xs"
                variant="ghost"
                icon={<SparklesIcon aria-hidden="true" className="size-3" />}
                onClick={() => onFillSample(sampleTableInput(selected))}
              >
                Fill input keys
              </Btn>
            )}
            {selected.outputs.length > 0 && (
              <Btn
                size="xs"
                variant="quiet"
                icon={<CopyIcon aria-hidden="true" className="size-3" />}
                onClick={copyCondition}
              >
                Copy branch condition
              </Btn>
            )}
            <ButtonLink to={ruleStudioPath(selected.logicKey)}>Open in Logic Studio</ButtonLink>
          </span>
        </Hint>
      )}
    </>
  );
}
