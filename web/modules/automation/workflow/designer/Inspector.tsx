import type { ReactNode } from 'react';
import { Code2Icon, CopyIcon, Trash2Icon, TriangleAlertIcon, XIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  RADIUS_CTRL,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { KIND_TITLES } from '../lib/graph';
import type { PublicationWords } from '../lib/publication';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';
import type { WorkflowIssue } from '../lib/workflowApi';
import { Alert } from '../components/Alert';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { KIND_VISUALS, stepIcon, stepKindLabel } from '../components/visuals';
import { issueCount } from './canvasHelpers';
import type { ExitChoice } from './canvasView';
import { SELECT_CLS } from './fieldKit';
import { InspectorSection, KindFields, type KindFieldsProps } from './StepFields';
import { StepScopeProvider } from './stepScope';

/** The settings column: beside the canvas from `md`, over it (only while open) below. */
export function InspectorAside({
  shown,
  label,
  children,
}: {
  readonly shown: boolean;
  readonly label: string;
  readonly children: ReactNode;
}) {
  return (
    <aside
      className={cn(
        'w-80 shrink-0 overflow-y-auto border-s border-edge bg-panel',
        'max-md:absolute max-md:inset-y-0 max-md:end-0 max-md:z-10 max-md:w-[min(20rem,100%)] max-md:shadow-2xl',
        !shown && 'max-md:hidden',
      )}
      aria-label={label}
    >
      {children}
    </aside>
  );
}

function CloseButton({ label, onClose }: { readonly label: string; readonly onClose: () => void }) {
  return (
    <button
      tabIndex={0}
      type="button"
      aria-label={label}
      onClick={onClose}
      className={cn(
        focusRing,
        RADIUS_CTRL,
        'grid size-7 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-ink',
      )}
    >
      <XIcon aria-hidden="true" className="size-3.5" />
    </button>
  );
}

/** "Next step" per exit: connect steps from the keyboard, without drawing a wire. */
function NextSteps({
  exits,
  onPoint,
}: {
  readonly exits: readonly ExitChoice[];
  readonly onPoint: (port: string | null, target: string | null) => void;
}) {
  if (exits.length === 0) return null;
  return (
    <InspectorSection title={exits.length === 1 ? 'Next step' : 'Next steps'}>
      {exits.map((exit) => {
        const known = exit.options.some((option) => option.id === exit.target);
        return (
          <Field
            key={exit.port?.id ?? 'plain'}
            label={exit.port ? `When “${exit.port.label}”` : 'Then'}
          >
            <select
              className={SELECT_CLS}
              value={exit.target}
              onChange={(e) => onPoint(exit.port?.id ?? null, e.target.value || null)}
            >
              <option value="">Nothing (the run ends here)</option>
              {exit.target && !known && <option value={exit.target}>The connected step</option>}
              {exit.options.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.title}
                </option>
              ))}
            </select>
          </Field>
        );
      })}
    </InspectorSection>
  );
}

/** The selected step's settings, written straight into its node data. */
export function StepInspector({
  node,
  nodes,
  edges,
  editable,
  problem,
  exits,
  onChange,
  onReplace,
  manualRecordType,
  onManualRecordType,
  called,
  onPointExit,
  onDuplicate,
  onDelete,
  onClose,
}: Omit<KindFieldsProps, 'onReplace'> & {
  readonly nodes: readonly WorkflowNode[];
  readonly edges: readonly WorkflowEdge[];
  readonly editable: boolean;
  readonly problem?: string | undefined;
  readonly exits: readonly ExitChoice[];
  readonly onReplace: () => void;
  readonly onPointExit: (port: string | null, target: string | null) => void;
  readonly onDuplicate?: (() => void) | undefined;
  readonly onDelete: () => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const kind = node.type ?? 'logic';
  const Icon = stepIcon(kind, node.data);
  const copyJson = async () => {
    try {
      await navigator.clipboard.writeText(JSON.stringify(node, null, 2));
      toast.push('Step JSON copied.', 'success');
    } catch {
      toast.push('Could not access clipboard.', 'error');
    }
  };
  return (
    <div className="flex flex-col gap-3 p-3">
      <header className="flex items-center gap-2">
        <span
          aria-hidden="true"
          className={cn(
            RADIUS_CTRL,
            'grid size-8 shrink-0 place-items-center',
            KIND_VISUALS[kind].tile,
          )}
        >
          <Icon className="size-4" />
        </span>
        <h2 className={cn(chromeText.title, 'min-w-0 flex-1 truncate')}>
          {stepKindLabel(kind, node.data)}
        </h2>
        <Btn
          variant="quiet"
          size="xs"
          icon={<Code2Icon aria-hidden="true" className="size-3.5" />}
          aria-label="Copy step JSON"
          title="Copy step JSON"
          onClick={() => void copyJson()}
        />
        {editable && onDuplicate && kind !== 'trigger' && (
          <Btn
            variant="quiet"
            size="xs"
            icon={<CopyIcon aria-hidden="true" className="size-3.5" />}
            aria-label="Duplicate step"
            title="Duplicate step (Ctrl/Cmd+D)"
            onClick={onDuplicate}
          />
        )}
        {editable && (
          <Btn
            variant="danger"
            size="xs"
            icon={<Trash2Icon aria-hidden="true" className="size-3.5" />}
            aria-label="Delete step"
            onClick={onDelete}
          />
        )}
        <CloseButton label="Close the step settings" onClose={onClose} />
      </header>
      {problem && <Alert tone="bad">{problem}</Alert>}
      <fieldset disabled={!editable} className="flex min-w-0 flex-col gap-3">
        {kind !== 'note' && (
          <Field label="Name">
            <TextInput
              value={node.data.title}
              placeholder={KIND_TITLES[kind]}
              onChange={(e) => onChange({ title: e.target.value })}
            />
          </Field>
        )}
        <StepScopeProvider
          nodeId={node.id}
          nodes={nodes}
          edges={edges}
          manualRecordType={manualRecordType}
        >
          <KindFields
            node={node}
            onChange={onChange}
            manualRecordType={manualRecordType}
            onManualRecordType={onManualRecordType}
            onReplace={editable ? onReplace : undefined}
            called={called}
          />
        </StepScopeProvider>
        <NextSteps exits={exits} onPoint={onPointExit} />
      </fieldset>
    </div>
  );
}

/** With nothing selected: the workflow itself: its name, what of it runs, and what the server flagged. */
export function WorkflowPanel({
  name,
  enabled,
  runs,
  editable,
  toggling,
  issues,
  titleOf,
  onName,
  onToggle,
  onSelectStep,
  onWaitingVersion,
  onClose,
}: {
  readonly name: string;
  readonly enabled: boolean;
  readonly runs: PublicationWords;
  readonly editable: boolean;
  readonly toggling: boolean;
  readonly issues: readonly WorkflowIssue[];
  readonly titleOf: (stepId: string) => string;
  readonly onName: (name: string) => void;
  readonly onToggle: (enabled: boolean) => void;
  readonly onSelectStep: (id: string) => void;
  /** Opens the version that waits for approval, while there is one. */
  readonly onWaitingVersion?: (() => void) | undefined;
  /** Small screens show the panel over the canvas; this hides it again. */
  readonly onClose?: (() => void) | undefined;
}) {
  return (
    <div className="flex flex-col gap-3 p-3">
      <header className="flex items-center gap-2">
        <h2 className={cn(chromeText.title, 'flex-1')}>Workflow</h2>
        {onClose && (
          <span className="md:hidden">
            <CloseButton label="Close the workflow settings" onClose={onClose} />
          </span>
        )}
      </header>
      <fieldset disabled={!editable} className="flex min-w-0 flex-col gap-3">
        <Field label="Name">
          <TextInput
            value={name}
            placeholder="Untitled workflow"
            onChange={(e) => onName(e.target.value)}
          />
        </Field>
      </fieldset>
      <div
        className={cn(
          RADIUS_CTRL,
          'flex items-start justify-between gap-2 border border-edge bg-panel2 px-2.5 py-2',
        )}
      >
        <div className="min-w-0">
          <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>{runs.label}</p>
          {runs.detail && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{runs.detail}</p>}
          {onWaitingVersion && (
            <Btn variant="quiet" size="xs" className="-ms-2 mt-1" onClick={onWaitingVersion}>
              See the version
            </Btn>
          )}
        </div>
        <EnabledSwitch
          enabled={enabled}
          busy={toggling}
          disabled={!editable}
          label="The workflow runs by itself"
          showText
          onChange={onToggle}
        />
      </div>
      {issues.length > 0 && (
        <InspectorSection title={`${issueCount(issues.length)} attention`}>
          <ul className="flex flex-col gap-1">
            {issues.map((issue, index) => (
              <li key={`${issue.nodeId ?? ''}:${index}`}>
                <button
                  tabIndex={!issue.nodeId ? -1 : 0}
                  type="button"
                  disabled={!issue.nodeId}
                  onClick={() => issue.nodeId && onSelectStep(issue.nodeId)}
                  className={cn(
                    focusRing,
                    chromeText.sm,
                    RADIUS_CTRL,
                    'flex w-full items-start gap-1.5 px-2 py-1.5 text-start enabled:hover:bg-panel2',
                    issue.severity === 'error' ? 'text-bad' : 'text-warn',
                  )}
                >
                  <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
                  <span className="min-w-0 break-words">
                    {issue.nodeId && (
                      <span className="block font-medium text-ink">{titleOf(issue.nodeId)}</span>
                    )}
                    {issue.message}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </InspectorSection>
      )}
    </div>
  );
}
