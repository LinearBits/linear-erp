import { useId, type DragEvent } from 'react';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ACTION_GROUPS, WORKFLOW_ACTIONS } from '../lib/actions';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { KIND_TITLES } from '../lib/graph';
import type { WorkflowNodeKind } from '../lib/types';
import { actionIcon, KIND_VISUALS } from '../components/visuals';

/** What a palette item adds: a step kind, or an action step preset to one action. */
export interface PaletteItem {
  readonly kind: WorkflowNodeKind;
  readonly actionId?: string | undefined;
}

export const PALETTE_MIME = 'application/x-erp-workflow-step';

const FLOW_KINDS: readonly { readonly kind: WorkflowNodeKind; readonly hint: string }[] = [
  { kind: 'trigger', hint: 'How the workflow starts' },
  { kind: 'condition', hint: 'Go one way if true, another if false' },
  { kind: 'branch', hint: 'Pick a path by a value' },
  { kind: 'delay', hint: 'Wait before the next step' },
  { kind: 'script', hint: 'Run a little code' },
  { kind: 'output', hint: 'End the run with a result' },
  { kind: 'note', hint: 'A sticky note on the canvas' },
];

function Item({
  icon: Icon,
  tile,
  label,
  hint,
  disabled,
  item,
  onAdd,
}: {
  readonly icon: LucideIcon;
  readonly tile: string;
  readonly label: string;
  readonly hint?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly item: PaletteItem;
  readonly onAdd: (item: PaletteItem) => void;
}) {
  const onDragStart = (event: DragEvent) => {
    event.dataTransfer.setData(PALETTE_MIME, JSON.stringify(item));
    event.dataTransfer.effectAllowed = 'copy';
  };
  return (
    <li>
      <button
        tabIndex={disabled ? -1 : 0}
        type="button"
        draggable={!disabled}
        disabled={disabled}
        onDragStart={onDragStart}
        onClick={() => onAdd(item)}
        className={cn(
          focusRing,
          RADIUS_CTRL,
          'flex w-full items-center gap-2 px-2 py-1.5 text-start hover:bg-panel2 disabled:cursor-not-allowed disabled:opacity-45',
        )}
      >
        <span
          aria-hidden="true"
          className={cn(RADIUS_CTRL, 'grid size-7 shrink-0 place-items-center', tile)}
        >
          <Icon className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate text-ink')}>{label}</span>
          {hint && <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{hint}</span>}
        </span>
      </button>
    </li>
  );
}

/** Steps to drag onto the canvas (or click to add at the centre): flow kinds, then the action catalog. */
export function Palette({
  hasTrigger,
  onAdd,
}: {
  readonly hasTrigger: boolean;
  readonly onAdd: (item: PaletteItem) => void;
}) {
  const idBase = useId();
  const catalog = useAutomationCatalog();
  const edgeFunctionsOff = catalog.data?.modules['edge_functions'] === false;
  return (
    <section aria-label="Add a step" className="flex flex-col gap-4 p-2">
      <section aria-labelledby={`${idBase}-flow`}>
        <h2
          id={`${idBase}-flow`}
          className={cn(chromeText.xs, 'px-2 pb-1 font-medium tracking-wide text-ink3 uppercase')}
        >
          Flow
        </h2>
        <ul className="flex flex-col gap-0.5">
          {FLOW_KINDS.map(({ kind, hint }) => (
            <Item
              key={kind}
              icon={KIND_VISUALS[kind].icon}
              tile={KIND_VISUALS[kind].tile}
              label={KIND_TITLES[kind]}
              hint={kind === 'trigger' && hasTrigger ? 'A workflow has one trigger' : hint}
              disabled={kind === 'trigger' && hasTrigger}
              item={{ kind }}
              onAdd={onAdd}
            />
          ))}
        </ul>
      </section>
      {ACTION_GROUPS.map((group) => (
        <section key={group} aria-labelledby={`${idBase}-${group}`}>
          <h2
            id={`${idBase}-${group}`}
            className={cn(chromeText.xs, 'px-2 pb-1 font-medium tracking-wide text-ink3 uppercase')}
          >
            {group}
          </h2>
          <ul className="flex flex-col gap-0.5">
            {WORKFLOW_ACTIONS.filter((action) => action.group === group).map((action) => {
              const moduleOff = action.id === 'edge_function' && edgeFunctionsOff;
              return (
                <Item
                  key={action.id}
                  icon={actionIcon(action.id)}
                  tile={KIND_VISUALS.action.tile}
                  label={action.label}
                  hint={moduleOff ? 'Edge Functions module is off' : undefined}
                  item={{ kind: 'action', actionId: action.id }}
                  onAdd={onAdd}
                />
              );
            })}
          </ul>
        </section>
      ))}
    </section>
  );
}
