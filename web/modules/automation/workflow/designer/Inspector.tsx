import type { ReactNode } from 'react';
import { Trash2Icon, TriangleAlertIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, RADIUS_CTRL, TextInput } from '@linearbits/sdk/ui';
import { KIND_TITLES } from '../lib/graph';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';
import type { WorkflowIssue } from '../lib/workflowApi';
import { Alert } from '../components/Alert';
import { EnabledSwitch } from '../components/EnabledSwitch';
import { KIND_VISUALS, stepIcon, stepKindLabel } from '../components/visuals';
import { issueCount } from './canvasHelpers';
import type { ExitChoice } from './canvasView';
import { SELECT_CLS, type Patch } from './fieldKit';
import { InspectorSection, KindFields } from './StepFields';
import { TemplateHelper } from './TemplateHelper';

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
  onPointExit,
  onDelete,
  onClose,
}: {
  readonly node: WorkflowNode;
  readonly nodes?: readonly WorkflowNode[] | undefined;
  readonly edges?: readonly WorkflowEdge[] | undefined;
  readonly editable: boolean;
  readonly problem?: string | undefined;
  readonly exits: readonly ExitChoice[];
  readonly onChange: Patch;
  readonly onPointExit: (port: string | null, target: string | null) => void;
  readonly onDelete: () => void;
  readonly onClose: () => void;
}) {
  const kind = node.type ?? 'logic';
  const Icon = stepIcon(kind, node.data);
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
        <KindFields node={node} onChange={onChange} />
        {kind !== 'note' && kind !== 'trigger' && nodes && edges && (
          <TemplateHelper nodeId={node.id} nodes={nodes} edges={edges} />
        )}
        <NextSteps exits={exits} onPoint={onPointExit} />
      </fieldset>
    </div>
  );
}

/** With nothing selected: the workflow itself — its name, its switch, and what the server flagged. */
export function WorkflowPanel({
  name,
  enabled,
  editable,
  toggling,
  issues,
  onName,
  onToggle,
  onSelectStep,
  onClose,
}: {
  readonly name: string;
  readonly enabled: boolean;
  readonly editable: boolean;
  readonly toggling: boolean;
  readonly issues: readonly WorkflowIssue[];
  readonly onName: (name: string) => void;
  readonly onToggle: (enabled: boolean) => void;
  readonly onSelectStep: (id: string) => void;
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
          'flex items-center justify-between gap-2 border border-edge bg-panel2 px-2.5 py-2',
        )}
      >
        <span className={cn(chromeText.sm, 'text-ink2')}>Triggers fire only while it is on.</span>
        <EnabledSwitch
          enabled={enabled}
          busy={toggling}
          disabled={!editable}
          label={enabled ? 'Turn the workflow off' : 'Turn the workflow on'}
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
                  <span>{issue.message}</span>
                </button>
              </li>
            ))}
          </ul>
        </InspectorSection>
      )}
    </div>
  );
}
