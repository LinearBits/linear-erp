import { ArrowDownIcon, ArrowUpIcon, CopyIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  Notice,
  RADIUS_CTRL,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { writeTextToClipboard } from '@erp/components/CopyButton';
import { DecisionTableGrid } from '../decision-table/DecisionTableGrid';
import { HIT_POLICIES, type HitPolicy } from '../decision-table/model';
import {
  branchLabel,
  freshId,
  KIND_LABEL,
  type ExpressionNode,
  type ExpressionRow,
  type GraphNode,
  type SwitchBranch,
  type SwitchNode,
  type TableNode,
} from './graph';

const asHitPolicy = (value: string): HitPolicy => (value === 'collect' ? 'collect' : 'first');

/**
 * The selected step of a decision tree, ready to change: its name and,
 * by kind, a switch's branches, an expression's fields, or a table's grid.
 * Every change goes to `onChange` as the whole step; nothing is kept here.
 */
function SchemaFieldChips({
  label,
  fields,
}: {
  readonly label: string;
  readonly fields: readonly string[];
}) {
  const toast = useToast();
  if (fields.length === 0) return null;
  return (
    <div className="flex flex-wrap items-center gap-1">
      <span className={cn(chromeText.xs, 'text-ink3')}>{label}:</span>
      {fields.map((field) => (
        <button
          tabIndex={0}
          key={field}
          type="button"
          onClick={() => {
            void writeTextToClipboard(field).then((ok) =>
              ok ? toast.push(`Copied ${field}`, 'success') : toast.push(field, 'info'),
            );
          }}
          className={cn(
            focusRing,
            RADIUS_CTRL,
            'inline-flex items-center gap-1 border border-edge bg-panel2 px-1.5 py-0.5 font-mono text-[12px] text-ink hover:border-accent hover:text-accent',
          )}
        >
          <CopyIcon aria-hidden="true" className="size-2.5 opacity-60" />
          {field}
        </button>
      ))}
    </div>
  );
}

export function StepInspector({
  step,
  readOnly,
  matchedRows,
  inputFields = [],
  outputFields = [],
  onChange,
  onRemoveBranch,
  onDelete,
}: {
  readonly step: GraphNode;
  readonly readOnly: boolean;
  /** Rows of this table the last scenario matched. */
  readonly matchedRows: ReadonlySet<string>;
  readonly inputFields?: readonly string[] | undefined;
  readonly outputFields?: readonly string[] | undefined;
  readonly onChange: (step: GraphNode) => void;
  readonly onRemoveBranch: (step: SwitchNode, branchId: string) => void;
  readonly onDelete: (step: GraphNode) => void;
}) {
  return (
    <ErpStack tight>
      <div className="flex items-end gap-2">
        <Field label={`${KIND_LABEL[step.kind]} name`} className="min-w-0 flex-1" dense>
          <TextInput
            value={step.name}
            disabled={readOnly}
            onChange={(e) => onChange({ ...step, name: e.target.value })}
          />
        </Field>
        {!readOnly && (
          <Btn
            size="sm"
            variant="quiet"
            aria-label={`Delete ${step.name}`}
            title="Delete step"
            icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
            onClick={() => onDelete(step)}
          />
        )}
      </div>
      {step.kind === 'request' && (
        <>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            The facts the ERP asks the rule about (the rule&apos;s input) enter here. Link it to the
            first step.
          </p>
          <SchemaFieldChips label="Rule inputs" fields={inputFields} />
        </>
      )}
      {step.kind === 'response' && (
        <>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Whatever reaches this step is the rule&apos;s answer. When several branches lead here,
            the one the decision took answers.
          </p>
          <SchemaFieldChips label="Expected outputs" fields={outputFields} />
        </>
      )}
      {step.kind === 'switch' && (
        <>
          <SchemaFieldChips label="Available inputs" fields={inputFields} />
          <SwitchFields
            step={step}
            readOnly={readOnly}
            onChange={onChange}
            onRemoveBranch={onRemoveBranch}
          />
        </>
      )}
      {step.kind === 'expression' && (
        <>
          <SchemaFieldChips label="Available inputs" fields={inputFields} />
          <ExpressionFields step={step} readOnly={readOnly} onChange={onChange} />
        </>
      )}
      {step.kind === 'table' && (
        <TableFields
          step={step}
          readOnly={readOnly}
          matchedRows={matchedRows}
          onChange={onChange}
        />
      )}
    </ErpStack>
  );
}

function SwitchFields({
  step,
  readOnly,
  onChange,
  onRemoveBranch,
}: {
  readonly step: SwitchNode;
  readonly readOnly: boolean;
  readonly onChange: (step: GraphNode) => void;
  readonly onRemoveBranch: (step: SwitchNode, branchId: string) => void;
}) {
  const setBranch = (id: string, condition: string) =>
    onChange({
      ...step,
      branches: step.branches.map((b) => (b.id === id ? { ...b, condition } : b)),
    });
  const move = (index: number, delta: -1 | 1) => {
    const target = index + delta;
    if (target < 0 || target >= step.branches.length) return;
    const next = [...step.branches];
    const [item] = next.splice(index, 1);
    if (!item) return;
    next.splice(target, 0, item);
    onChange({ ...step, branches: next });
  };
  const add = () => {
    const fresh: SwitchBranch = { id: freshId('branch'), condition: 'amount > 0' };
    // A new branch goes before a trailing otherwise branch, which must stay last.
    const last = step.branches.at(-1);
    const branches =
      step.hitPolicy === 'first' && last && last.condition.trim() === ''
        ? [...step.branches.slice(0, -1), fresh, last]
        : [...step.branches, fresh];
    onChange({ ...step, branches });
  };
  return (
    <>
      <Field
        label="Branches taken"
        hint="First match sends the request down the first branch whose condition holds; every match sends it down each one."
        dense
      >
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={step.hitPolicy}
          disabled={readOnly}
          onChange={(e) => onChange({ ...step, hitPolicy: asHitPolicy(e.target.value) })}
        >
          <option value="first">First match</option>
          <option value="collect">Every match</option>
        </select>
      </Field>
      <ol className="m-0 flex list-none flex-col gap-2 p-0" aria-label={`Branches of ${step.name}`}>
        {step.branches.map((branch, index) => (
          <li key={branch.id} className="flex items-end gap-1">
            <Field
              label={`Branch ${index + 1}`}
              hint={branch.condition.trim() ? undefined : branchLabel(step, branch)}
              className="min-w-0 flex-1"
              dense
            >
              <TextInput
                value={branch.condition}
                disabled={readOnly}
                placeholder="Blank: otherwise"
                spellCheck={false}
                className="font-mono"
                onChange={(e) => setBranch(branch.id, e.target.value)}
              />
            </Field>
            {!readOnly && (
              <>
                <Btn
                  size="sm"
                  variant="quiet"
                  aria-label={`Move branch ${index + 1} up`}
                  disabled={index === 0}
                  icon={<ArrowUpIcon aria-hidden="true" className="size-3" />}
                  onClick={() => move(index, -1)}
                />
                <Btn
                  size="sm"
                  variant="quiet"
                  aria-label={`Move branch ${index + 1} down`}
                  disabled={index === step.branches.length - 1}
                  icon={<ArrowDownIcon aria-hidden="true" className="size-3" />}
                  onClick={() => move(index, 1)}
                />
                <Btn
                  size="sm"
                  variant="quiet"
                  aria-label={`Remove branch ${index + 1}`}
                  disabled={step.branches.length === 1}
                  icon={<Trash2Icon aria-hidden="true" className="size-3" />}
                  onClick={() => onRemoveBranch(step, branch.id)}
                />
              </>
            )}
          </li>
        ))}
      </ol>
      {!readOnly && (
        <Btn
          size="xs"
          variant="ghost"
          icon={<PlusIcon aria-hidden="true" className="size-3" />}
          onClick={add}
        >
          Add branch
        </Btn>
      )}
      <p className={cn(chromeText.xs, 'text-ink3')}>
        A condition reads the request&apos;s fields, like <code>amount &gt;= 1000</code> or{' '}
        <code>customer_tier == &quot;gold&quot; and channel != &quot;pos&quot;</code>. Drag from a
        branch&apos;s dot to the step it leads to.
      </p>
    </>
  );
}

function ExpressionFields({
  step,
  readOnly,
  onChange,
}: {
  readonly step: ExpressionNode;
  readonly readOnly: boolean;
  readonly onChange: (step: GraphNode) => void;
}) {
  const setRow = (id: string, patch: Partial<ExpressionRow>) =>
    onChange({
      ...step,
      rows: step.rows.map((row) => (row.id === id ? { ...row, ...patch } : row)),
    });
  return (
    <>
      <ErpSwitch
        label="Keep the request's fields"
        hint="On: the next step receives the request with these fields added. Off: only these fields."
        checked={step.passThrough}
        disabled={readOnly}
        onChange={(passThrough) => onChange({ ...step, passThrough })}
      />
      <ul
        className="m-0 flex list-none flex-col gap-2 p-0"
        aria-label={`Fields set by ${step.name}`}
      >
        {step.rows.map((row, index) => (
          <li key={row.id} className="flex items-end gap-1">
            <Field label={`Field ${index + 1}`} className="w-36 shrink-0" dense>
              <TextInput
                value={row.key}
                disabled={readOnly}
                spellCheck={false}
                className="font-mono"
                onChange={(e) => setRow(row.id, { key: e.target.value })}
              />
            </Field>
            <Field label="Becomes" className="min-w-0 flex-1" dense>
              <TextInput
                value={row.value}
                disabled={readOnly}
                spellCheck={false}
                className="font-mono"
                onChange={(e) => setRow(row.id, { value: e.target.value })}
              />
            </Field>
            {!readOnly && (
              <Btn
                size="sm"
                variant="quiet"
                aria-label={`Remove field ${index + 1}`}
                disabled={step.rows.length === 1}
                icon={<Trash2Icon aria-hidden="true" className="size-3" />}
                onClick={() =>
                  onChange({ ...step, rows: step.rows.filter((r) => r.id !== row.id) })
                }
              />
            )}
          </li>
        ))}
      </ul>
      {!readOnly && (
        <Btn
          size="xs"
          variant="ghost"
          icon={<PlusIcon aria-hidden="true" className="size-3" />}
          onClick={() =>
            onChange({
              ...step,
              rows: [
                ...step.rows,
                { id: freshId('expr'), key: `field_${step.rows.length + 1}`, value: '0' },
              ],
            })
          }
        >
          Add field
        </Btn>
      )}
      <p className={cn(chromeText.xs, 'text-ink3')}>
        A value is an expression of the rule engine: a number, <code>&quot;text&quot;</code>, or a
        formula such as <code>amount * 0.05</code> or{' '}
        <code>customer_tier == &quot;gold&quot; ? 10 : 0</code>.
      </p>
    </>
  );
}

function TableFields({
  step,
  readOnly,
  matchedRows,
  onChange,
}: {
  readonly step: TableNode;
  readonly readOnly: boolean;
  readonly matchedRows: ReadonlySet<string>;
  readonly onChange: (step: GraphNode) => void;
}) {
  const table = step.table;
  return (
    <>
      <ErpSwitch
        label="Keep the fields it received"
        hint="On: the answer is what the table received plus its outputs. Off: its outputs only."
        checked={step.passThrough}
        disabled={readOnly}
        onChange={(passThrough) => onChange({ ...step, passThrough })}
      />
      {table ? (
        <>
          <Field label="Hit policy" className="w-44" dense>
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={table.hitPolicy}
              disabled={readOnly}
              onChange={(e) =>
                onChange({ ...step, table: { ...table, hitPolicy: asHitPolicy(e.target.value) } })
              }
            >
              {HIT_POLICIES.map((p) => (
                <option key={p.value} value={p.value}>
                  {p.label}
                </option>
              ))}
            </select>
          </Field>
          <fieldset disabled={readOnly} className="m-0 min-w-0 border-0 p-0">
            <legend className="sr-only">{step.name} rows</legend>
            <DecisionTableGrid
              doc={table}
              matched={matchedRows}
              onChange={(next) => onChange({ ...step, table: next })}
            />
          </fieldset>
        </>
      ) : (
        <Notice
          badge="Read only"
          badgeTone="warning"
          title="This table is kept as stored"
          description={`The grid cannot show it: ${step.reason ?? 'its cells are computed'}. It still runs, and the rest of the tree can be edited around it.`}
        />
      )}
    </>
  );
}
