import { useState } from 'react';
import { ArrowDownIcon, ArrowUpIcon, PlusIcon, Trash2Icon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ANY_VALUE } from '../decision-table/conditions';
import { ConditionCell } from '../decision-table/ConditionCell';
import { FieldSelect } from '../decision-table/CellInputs';
import type { HitPolicy } from '../decision-table/model';
import { conditionCellProblem } from '../decision-table/problems';
import { firstField } from '../lib/newRule';
import { unlistedField, type RuleOption, type RuleVocabulary } from '../lib/ruleFields';
import { readTests, type BranchTest } from './branchTests';
import {
  branchLabel,
  branchSource,
  isOtherwise,
  type DecisionGraph,
  type SwitchBranch,
  type SwitchNode,
} from './graph';
import { newBranch } from './graphEdit';
import { NextStep, type LinkStep } from './NextStep';

interface SplitProps {
  readonly step: SwitchNode;
  readonly graph: DecisionGraph;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly onChange: (step: SwitchNode) => void;
}

function sourceOrBlank(branch: SwitchBranch): string {
  try {
    return branchSource(branch);
  } catch {
    return '';
  }
}

/** The tests of one way, each a field and what must be so about it. */
function Tests({
  name,
  tests,
  words,
  roles,
  onChange,
}: {
  readonly name: string;
  readonly tests: readonly BranchTest[];
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly onChange: (tests: readonly BranchTest[]) => void;
}) {
  const set = (index: number, test: BranchTest) =>
    onChange(tests.map((other, at) => (at === index ? test : other)));
  return (
    <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
      {tests.map((test, index) => {
        const field = words.readByPath.get(test.field) ?? unlistedField(test.field);
        const label = `${name}, condition ${index + 1}`;
        const problem = test.cell.op === 'any' ? null : conditionCellProblem(field, test.cell);
        return (
          <li key={index} className="flex min-w-0 flex-wrap items-start gap-1">
            <span className={cn(chromeText.xs, 'w-7 shrink-0 pt-1.5 text-ink3')}>
              {index === 0 ? 'If' : 'and'}
            </span>
            <div className="min-w-0 flex-[1_1_9rem]">
              <FieldSelect
                name={`${label}: field`}
                groups={words.reads}
                value={test.field}
                onChange={(path) => set(index, { field: path, cell: ANY_VALUE })}
              />
            </div>
            <div className="min-w-0 flex-[2_1_14rem]">
              <ConditionCell
                key={test.field}
                asks
                name={label}
                marks={problem ? { 'aria-invalid': true } : {}}
                field={field}
                words={words}
                roles={roles}
                cell={test.cell}
                onChange={(cell) => set(index, { ...test, cell })}
              />
              {problem && <p className={cn(chromeText.xs, 'm-0 mt-1 text-bad')}>{problem}</p>}
            </div>
            <Btn
              size="sm"
              variant="quiet"
              aria-label={`Remove ${label.toLowerCase()}`}
              icon={<XIcon aria-hidden="true" className="size-3" />}
              onClick={() => onChange(tests.filter((_, at) => at !== index))}
            />
          </li>
        );
      })}
    </ul>
  );
}

/** One way out of a split: what must be so to take it, and the step it leads to. */
function Way({
  step,
  branch,
  index,
  graph,
  words,
  roles,
  onChange,
  onRemove,
  onMove,
  onLink,
}: SplitProps & {
  readonly branch: SwitchBranch;
  readonly index: number;
  readonly onRemove: () => void;
  readonly onMove: (delta: -1 | 1) => void;
  readonly onLink: LinkStep;
}) {
  const name = `Way ${index + 1}`;
  const [writing, setWriting] = useState(!branch.tests && !isOtherwise(branch));
  const last = index === step.branches.length - 1;
  const set = (next: SwitchBranch) =>
    onChange({ ...step, branches: step.branches.map((b) => (b.id === branch.id ? next : b)) });
  const setTests = (tests: readonly BranchTest[]) => set({ ...branch, condition: '', tests });
  const asWords = isOtherwise(branch) ? [] : readTests(branch.condition);

  return (
    <li
      data-row-key={branch.id}
      className="flex min-w-0 flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-2"
    >
      <div className="flex items-center gap-1">
        <strong className={cn(chromeText.xs, 'min-w-0 flex-1 font-semibold text-ink')}>
          {isOtherwise(branch) ? `${name}: ${branchLabel(step, branch, words)}` : name}
        </strong>
        <Btn
          size="sm"
          variant="quiet"
          aria-label={`Move way ${index + 1} up`}
          disabled={index === 0}
          icon={<ArrowUpIcon aria-hidden="true" className="size-3" />}
          onClick={() => onMove(-1)}
        />
        <Btn
          size="sm"
          variant="quiet"
          aria-label={`Move way ${index + 1} down`}
          disabled={last}
          icon={<ArrowDownIcon aria-hidden="true" className="size-3" />}
          onClick={() => onMove(1)}
        />
        <Btn
          size="sm"
          variant="quiet"
          aria-label={`Remove way ${index + 1}`}
          disabled={step.branches.length === 1}
          icon={<Trash2Icon aria-hidden="true" className="size-3" />}
          onClick={onRemove}
        />
      </div>
      {writing ? (
        <Field label={`${name}: own expression`} dense>
          <TextInput
            value={branch.condition}
            spellCheck={false}
            className="font-mono"
            onChange={(event) =>
              set({ ...branch, tests: undefined, condition: event.target.value })
            }
          />
        </Field>
      ) : (
        branch.tests &&
        branch.tests.length > 0 && (
          <Tests name={name} tests={branch.tests} words={words} roles={roles} onChange={setTests} />
        )
      )}
      <div className="flex flex-wrap items-center gap-1">
        {writing ? (
          asWords && (
            <Btn
              size="xs"
              variant="quiet"
              onClick={() => {
                setWriting(false);
                setTests(asWords);
              }}
            >
              Choose fields instead
            </Btn>
          )
        ) : (
          <>
            <Btn
              size="xs"
              variant="quiet"
              icon={<PlusIcon aria-hidden="true" className="size-3" />}
              onClick={() =>
                setTests([
                  ...(branch.tests ?? []),
                  { field: firstField(words)?.path ?? '', cell: ANY_VALUE },
                ])
              }
            >
              {isOtherwise(branch) ? 'Ask something' : 'And…'}
            </Btn>
            <Btn
              size="xs"
              variant="quiet"
              onClick={() => {
                setWriting(true);
                set({ ...branch, tests: undefined, condition: sourceOrBlank(branch) });
              }}
            >
              Write it as an expression
            </Btn>
          </>
        )}
      </div>
      <NextStep
        graph={graph}
        source={step.id}
        branch={branch.id}
        label={`${name} goes to`}
        onLink={onLink}
      />
    </li>
  );
}

const TAKEN: readonly { readonly value: HitPolicy; readonly label: string }[] = [
  { value: 'first', label: 'The first way that fits' },
  { value: 'collect', label: 'Every way that fits' },
];

/** A split of a tree: its ways out, read from the top. */
export function SplitFields({
  onRemoveBranch,
  onLink,
  ...props
}: SplitProps & {
  readonly onRemoveBranch: (step: SwitchNode, branchId: string) => void;
  readonly onLink: LinkStep;
}) {
  const { step, words, onChange } = props;
  const move = (index: number, delta: -1 | 1) => {
    const next = [...step.branches];
    const [item] = next.splice(index, 1);
    if (!item) return;
    next.splice(index + delta, 0, item);
    onChange({ ...step, branches: next });
  };
  const add = () => {
    const fresh = newBranch(firstField(words)?.path ?? '');
    // A new way goes before the one for every other case, which must stay last.
    const last = step.branches.at(-1);
    const branches =
      step.hitPolicy === 'first' && last && isOtherwise(last)
        ? [...step.branches.slice(0, -1), fresh, last]
        : [...step.branches, fresh];
    onChange({ ...step, branches });
  };
  return (
    <>
      <Field label="Which way is taken" className="max-w-xs" dense>
        <select
          className={cn(INPUT_CLS, 'erp-select')}
          value={step.hitPolicy}
          onChange={(event) =>
            onChange({
              ...step,
              hitPolicy: event.target.value === 'collect' ? 'collect' : 'first',
            })
          }
        >
          {TAKEN.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </Field>
      <ol className="m-0 flex list-none flex-col gap-2 p-0" aria-label={`Ways out of ${step.name}`}>
        {step.branches.map((branch, index) => (
          <Way
            key={branch.id}
            {...props}
            branch={branch}
            index={index}
            onRemove={() => onRemoveBranch(step, branch.id)}
            onMove={(delta) => move(index, delta)}
            onLink={onLink}
          />
        ))}
      </ol>
      <Btn
        size="xs"
        className="self-start"
        icon={<PlusIcon aria-hidden="true" className="size-3" />}
        onClick={add}
      >
        Add a way
      </Btn>
    </>
  );
}
