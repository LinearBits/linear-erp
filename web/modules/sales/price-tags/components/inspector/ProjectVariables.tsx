import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { AlertCircleIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import type { ProjectVariable } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import {
  MAX_VARIABLES,
  MAX_VARIABLE_VALUE_LENGTH,
  variableKeyProblem,
  variableUsage,
} from '../../lib/projectVariables';
import { pluralize } from '../editor/editorChrome';
import { IconButton, InspectorSection } from './controls';
import type { JSX } from 'react';

const NO_VARIABLES: readonly ProjectVariable[] = [];
const NOTICE_MS = 6000;

type FocusTarget = { index: number; select: boolean } | 'add';

function textBoxes(count: number): string {
  return `${count} text ${count === 1 ? 'box' : 'boxes'}`;
}

export function ProjectVariablesSection(): JSX.Element {
  const stored = useProjectStore((state) => state.settings.variables);
  const variables = stored ?? NO_VARIABLES;
  const nodes = useProjectStore((state) => state.nodes);
  const addVariable = useProjectStore((state) => state.addVariable);
  const renameVariable = useProjectStore((state) => state.renameVariable);
  const setVariableValue = useProjectStore((state) => state.setVariableValue);
  const removeVariable = useProjectStore((state) => state.removeVariable);

  const usage = useMemo(() => variableUsage(nodes, variables), [nodes, variables]);
  const [notice, setNotice] = useState('');
  const nameInputs = useRef<Array<HTMLInputElement | null>>([]);
  const addButton = useRef<HTMLButtonElement>(null);
  const pendingFocus = useRef<FocusTarget | null>(null);
  const atLimit = variables.length >= MAX_VARIABLES;

  useEffect(() => {
    const target = pendingFocus.current;
    if (target === null) return;
    pendingFocus.current = null;
    if (target === 'add') {
      addButton.current?.focus();
      return;
    }
    const input = nameInputs.current[target.index];
    input?.focus();
    if (target.select) input?.select();
  }, [variables]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(''), NOTICE_MS);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const add = () => {
    if (addVariable() === null) return;
    pendingFocus.current = { index: variables.length, select: true };
    setNotice('');
  };

  const rename = (key: string, nextKey: string) => {
    const uses = usage.get(key) ?? 0;
    if (!renameVariable(key, nextKey)) return;
    setNotice(uses > 0 ? `Renamed to {${nextKey}} in ${textBoxes(uses)}.` : '');
  };

  const remove = (index: number, key: string) => {
    const uses = usage.get(key) ?? 0;
    removeVariable(key);
    pendingFocus.current =
      variables.length > 1
        ? { index: Math.min(index, variables.length - 2), select: false }
        : 'add';
    setNotice(
      uses > 0
        ? `Deleted {${key}}. ${uses === 1 ? '1 text box shows' : `${uses} text boxes show`} it as typed — undo to bring it back.`
        : `Deleted {${key}}.`,
    );
  };

  return (
    <InspectorSection
      id="project.variables"
      title="Variables"
      summary={variables.length === 0 ? 'None' : pluralize(variables.length, 'variable')}
    >
      {variables.length === 0 ? (
        <p className="project-rows__hint">
          Name a value once — a campaign, hotline or branch — then type{' '}
          <code dir="ltr">{'{campaign}'}</code> in any text to print it on every design.
        </p>
      ) : (
        <>
          <ul className="variable-rows" aria-label="Project variables">
            {variables.map((variable, index) => (
              <VariableRow
                key={index}
                variable={variable}
                variables={variables}
                uses={usage.get(variable.key) ?? 0}
                inputRef={(input) => {
                  nameInputs.current[index] = input;
                }}
                onRename={(nextKey) => rename(variable.key, nextKey)}
                onKeepName={(problem) => setNotice(`Kept the name {${variable.key}}. ${problem}`)}
                onValue={(value) => setVariableValue(variable.key, value)}
                onRemove={() => remove(index, variable.key)}
              />
            ))}
          </ul>
          <p className="variable-rows__help">
            Type <code dir="ltr">{`{${variables[0]!.key}}`}</code> in any text or pick it under
            Insert field; modifiers work too, as in{' '}
            <code dir="ltr">{`{${variables[0]!.key}|upper}`}</code>.
          </p>
        </>
      )}
      <p className="project-rows__notice" role="status" aria-live="polite">
        {notice}
      </p>
      <button
        tabIndex={atLimit ? -1 : 0}
        ref={addButton}
        type="button"
        className="button button--small project-rows__new"
        disabled={atLimit}
        onClick={add}
      >
        <PlusIcon size={14} aria-hidden="true" />
        Add variable
      </button>
      {atLimit ? (
        <p className="variable-rows__help">A project holds up to {MAX_VARIABLES} variables.</p>
      ) : null}
    </InspectorSection>
  );
}

interface VariableRowProps {
  variable: ProjectVariable;
  variables: readonly ProjectVariable[];
  uses: number;
  inputRef: (input: HTMLInputElement | null) => void;
  onRename(nextKey: string): void;
  onKeepName(problem: string): void;
  onValue(value: string): void;
  onRemove(): void;
}

function VariableRow({
  variable,
  variables,
  uses,
  inputRef,
  onRename,
  onKeepName,
  onValue,
  onRemove,
}: VariableRowProps): JSX.Element {
  const [draftKey, setDraftKey] = useState(variable.key);
  const [draftValue, setDraftValue] = useState(variable.value);
  const [editingKey, setEditingKey] = useState(false);
  const [editingValue, setEditingValue] = useState(false);
  const id = useId();

  useEffect(() => {
    if (!editingKey) setDraftKey(variable.key);
  }, [variable.key, editingKey]);

  useEffect(() => {
    if (!editingValue) setDraftValue(variable.value);
  }, [variable.value, editingValue]);

  const problem =
    draftKey === variable.key ? null : variableKeyProblem(draftKey, variables, variable.key);

  const commitKey = () => {
    if (draftKey === variable.key) return;
    if (problem) onKeepName(problem);
    else onRename(draftKey);
  };

  const commitValue = () => {
    if (draftValue !== variable.value) onValue(draftValue);
  };

  return (
    <li className="variable-row">
      <div className="variable-row__key">
        <span className="variable-row__brace" aria-hidden="true">
          {'{'}
        </span>
        <input
          ref={inputRef}
          className="input"
          type="text"
          dir="ltr"
          value={draftKey}
          maxLength={64}
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
          aria-label="Variable name"
          aria-invalid={problem !== null}
          aria-describedby={problem ? `${id}-error` : `${id}-uses`}
          onFocus={() => setEditingKey(true)}
          onChange={(event) => setDraftKey(event.target.value)}
          onBlur={() => {
            setEditingKey(false);
            commitKey();
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              if (!problem) commitKey();
            } else if (event.key === 'Escape') {
              event.preventDefault();
              event.stopPropagation();
              setDraftKey(variable.key);
            }
          }}
        />
        <span className="variable-row__brace" aria-hidden="true">
          {'}'}
        </span>
      </div>
      {problem ? (
        <small id={`${id}-error`} className="variable-row__error" role="alert">
          <AlertCircleIcon size={11} aria-hidden="true" />
          {problem}
        </small>
      ) : null}
      <input
        className="input variable-row__value"
        type="text"
        dir="auto"
        value={draftValue}
        maxLength={MAX_VARIABLE_VALUE_LENGTH}
        placeholder="Value"
        aria-label={`Value of ${variable.key}`}
        onFocus={() => setEditingValue(true)}
        onChange={(event) => setDraftValue(event.target.value)}
        onBlur={() => {
          setEditingValue(false);
          commitValue();
        }}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            commitValue();
          } else if (event.key === 'Escape') {
            event.preventDefault();
            event.stopPropagation();
            setDraftValue(variable.value);
          }
        }}
      />
      <div className="variable-row__footer">
        <small id={`${id}-uses`} className="variable-row__uses">
          {uses === 0 ? 'Not used yet' : `Used in ${textBoxes(uses)}`}
        </small>
        <IconButton title={`Delete variable ${variable.key}`} danger onClick={onRemove}>
          <Trash2Icon size={14} />
        </IconButton>
      </div>
    </li>
  );
}
