import { useMemo, useState } from 'react';
import { ErpDialog } from '@erp/components/ErpDialog';
import { SearchField } from '@erp/components/HubParts';
import { chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { WORKFLOW_ACTIONS } from '../lib/actions';
import { KIND_TITLES } from '../lib/graph';
import type { WorkflowNodeKind } from '../lib/types';
import { actionIcon, KIND_VISUALS } from '../components/visuals';
import type { PaletteItem } from './Palette';

const FLOW_ITEMS: readonly {
  readonly kind: WorkflowNodeKind;
  readonly label: string;
  readonly hint: string;
}[] = [
  { kind: 'trigger', label: KIND_TITLES.trigger, hint: 'How the workflow starts' },
  { kind: 'condition', label: KIND_TITLES.condition, hint: 'True / false split' },
  { kind: 'branch', label: KIND_TITLES.branch, hint: 'Multi-way branch' },
  { kind: 'delay', label: KIND_TITLES.delay, hint: 'Wait before continuing' },
  { kind: 'script', label: KIND_TITLES.script, hint: 'Run a little code' },
  { kind: 'output', label: KIND_TITLES.output, hint: 'End with a result' },
  { kind: 'note', label: KIND_TITLES.note, hint: 'Sticky note' },
];

/** Keyboard-driven quick-add step picker (`a` or toolbar button) for the workflow designer. */
export function QuickAddSheet({
  open,
  hasTrigger,
  onPick,
  onClose,
}: {
  readonly open: boolean;
  readonly hasTrigger: boolean;
  readonly onPick: (item: PaletteItem) => void;
  readonly onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const entries = useMemo(() => {
    const term = query.trim().toLowerCase();
    const flow = FLOW_ITEMS.filter((f) => !(f.kind === 'trigger' && hasTrigger)).map((f) => ({
      id: `flow:${f.kind}`,
      label: f.label,
      group: 'Flow',
      hint: f.hint,
      icon: KIND_VISUALS[f.kind].icon,
      tile: KIND_VISUALS[f.kind].tile,
      item: { kind: f.kind } as PaletteItem,
    }));
    const actions = WORKFLOW_ACTIONS.map((a) => ({
      id: `action:${a.id}`,
      label: a.label,
      group: a.group,
      hint: a.group,
      icon: actionIcon(a.id),
      tile: KIND_VISUALS.action.tile,
      item: { kind: 'action', actionId: a.id } as PaletteItem,
    }));
    const all = [...flow, ...actions];
    if (!term) return all;
    return all.filter((e) => `${e.label} ${e.group} ${e.hint}`.toLowerCase().includes(term));
  }, [hasTrigger, query]);

  return (
    <ErpDialog open={open} onClose={onClose} size="small" title="Quick add step">
      <div className="flex flex-col gap-2.5">
        <SearchField
          label="Search steps"
          placeholder="Search actions, conditions, rules…"
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
        />
        <ul className="m-0 max-h-72 list-none space-y-1 overflow-y-auto p-0">
          {entries.length === 0 ? (
            <li className={cn(chromeText.xs, 'px-2 py-4 text-center text-ink3')}>
              No matching step.
            </li>
          ) : (
            entries.map((entry) => {
              const Icon = entry.icon;
              return (
                <li key={entry.id}>
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => {
                      onPick(entry.item);
                      setQuery('');
                      onClose();
                    }}
                    className={cn(
                      RADIUS_CTRL,
                      'flex w-full items-center gap-2 px-2 py-1.5 text-start hover:bg-panel2',
                    )}
                  >
                    <span
                      className={cn(
                        RADIUS_CTRL,
                        'grid size-7 shrink-0 place-items-center',
                        entry.tile,
                      )}
                    >
                      <Icon className="size-3.5" aria-hidden="true" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                        {entry.label}
                      </span>
                      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                        {entry.hint}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })
          )}
        </ul>
      </div>
    </ErpDialog>
  );
}
