import { useId, useMemo, useState, type DragEvent } from 'react';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { ACTION_GROUPS, WORKFLOW_ACTIONS } from '../lib/actions';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { KIND_TITLES } from '../lib/graph';
import type { WorkflowNodeKind } from '../lib/types';
import { actionIcon, KIND_VISUALS } from '../components/visuals';

export interface PaletteItem {
  readonly kind: WorkflowNodeKind;
  readonly actionId?: string | undefined;
}

export const PALETTE_MIME = 'application/x-erp-workflow-step';

const FLOW_KINDS: readonly { readonly kind: WorkflowNodeKind; readonly hint: string }[] = [
  { kind: 'trigger', hint: 'How it starts' },
  { kind: 'condition', hint: 'True / false split' },
  { kind: 'branch', hint: 'Pick path by value' },
  { kind: 'delay', hint: 'Wait before next' },
  { kind: 'script', hint: 'Run code' },
  { kind: 'output', hint: 'End with result' },
  { kind: 'note', hint: 'Sticky note' },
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
          'flex w-full items-center gap-2 px-1.5 py-1 text-start hover:bg-panel2 disabled:cursor-not-allowed disabled:opacity-45',
        )}
      >
        <span
          aria-hidden="true"
          className={cn(RADIUS_CTRL, 'grid size-6 shrink-0 place-items-center', tile)}
        >
          <Icon className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>{label}</span>
          {hint && <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{hint}</span>}
        </span>
      </button>
    </li>
  );
}

/** Compact step palette with instant search and category filter pills. */
export function Palette({
  hasTrigger,
  onAdd,
}: {
  readonly hasTrigger: boolean;
  readonly onAdd: (item: PaletteItem) => void;
}) {
  const idBase = useId();
  const catalog = useAutomationCatalog();
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<string>('All');
  const edgeFunctionsOff = catalog.data?.modules['edge_functions'] === false;
  const term = query.trim().toLowerCase();

  const visibleFlow = useMemo(
    () =>
      (category === 'All' || category === 'Flow' ? FLOW_KINDS : []).filter(
        ({ kind, hint }) =>
          !term || `${KIND_TITLES[kind]} ${hint} flow`.toLowerCase().includes(term),
      ),
    [category, term],
  );
  const categories = ['All', 'Flow', ...ACTION_GROUPS];

  return (
    <section aria-label="Add a step" className="flex flex-col gap-2.5 p-2">
      <SearchField
        label="Search palette"
        placeholder="Find step…"
        value={query}
        onChange={setQuery}
        onClear={() => setQuery('')}
      />
      <div className="flex flex-wrap gap-1" role="group" aria-label="Step categories">
        {categories.map((cat) => (
          <button
            tabIndex={0}
            key={cat}
            type="button"
            aria-pressed={category === cat}
            onClick={() => setCategory(cat)}
            className={cn(
              chromeText.xs,
              focusRing,
              'rounded-full border px-2 py-0.5 transition-colors',
              category === cat
                ? 'border-accent bg-accentbg text-ink font-medium'
                : 'border-edge bg-panel text-ink3 hover:text-ink',
            )}
          >
            {cat}
          </button>
        ))}
      </div>
      {visibleFlow.length > 0 && (
        <section aria-labelledby={`${idBase}-flow`}>
          <h2
            id={`${idBase}-flow`}
            className={cn(
              chromeText.xs,
              'px-1.5 pb-1 font-medium tracking-wide text-ink3 uppercase',
            )}
          >
            Flow
          </h2>
          <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
            {visibleFlow.map(({ kind, hint }) => (
              <Item
                key={kind}
                icon={KIND_VISUALS[kind].icon}
                tile={KIND_VISUALS[kind].tile}
                label={KIND_TITLES[kind]}
                hint={kind === 'trigger' && hasTrigger ? 'Already added' : hint}
                disabled={kind === 'trigger' && hasTrigger}
                item={{ kind }}
                onAdd={onAdd}
              />
            ))}
          </ul>
        </section>
      )}
      {ACTION_GROUPS.filter((group) => category === 'All' || category === group).map((group) => {
        const actions = WORKFLOW_ACTIONS.filter(
          (action) =>
            action.group === group &&
            (!term || `${action.label} ${group}`.toLowerCase().includes(term)),
        );
        if (actions.length === 0) return null;
        return (
          <section key={group} aria-labelledby={`${idBase}-${group}`}>
            <h2
              id={`${idBase}-${group}`}
              className={cn(
                chromeText.xs,
                'px-1.5 pb-1 font-medium tracking-wide text-ink3 uppercase',
              )}
            >
              {group}
            </h2>
            <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
              {actions.map((action) => {
                const moduleOff = action.id === 'edge_function' && edgeFunctionsOff;
                return (
                  <Item
                    key={action.id}
                    icon={actionIcon(action.id)}
                    tile={KIND_VISUALS.action.tile}
                    label={action.label}
                    hint={moduleOff ? 'Module off' : undefined}
                    item={{ kind: 'action', actionId: action.id }}
                    onAdd={onAdd}
                  />
                );
              })}
            </ul>
          </section>
        );
      })}
    </section>
  );
}
