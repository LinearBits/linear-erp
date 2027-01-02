import { useMemo, useState } from 'react';
import { CheckCircle2Icon, TriangleAlertIcon } from 'lucide-react';
import { Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ErpDialog } from '@erp/components/ErpDialog';
import { SearchField } from '@erp/components/HubParts';
import { Segments } from '@erp/components/Segments';
import { countOf } from '@erp/kit/format';
import { stepIcon, stepKindLabel } from '../components/visuals';
import type { WorkflowNode } from '../lib/types';
import type { CanvasLintIssue } from './canvasLint';

/** Compact dialog combining the Step Outline jumper and live Canvas Lint issue list. */
export function DesignerOutlineSheet({
  open,
  nodes,
  issues,
  initialTab = 'outline',
  onSelect,
  onClose,
}: {
  readonly open: boolean;
  readonly nodes: readonly WorkflowNode[];
  readonly issues: readonly CanvasLintIssue[];
  readonly initialTab?: 'outline' | 'lint' | undefined;
  readonly onSelect: (nodeId: string) => void;
  readonly onClose: () => void;
}) {
  const [tab, setTab] = useState<'outline' | 'lint'>(initialTab);
  const [query, setQuery] = useState('');
  const steps = useMemo(
    () =>
      nodes
        .filter((n) => n.type !== 'note')
        .filter((n) => {
          const term = query.trim().toLowerCase();
          if (!term) return true;
          return `${n.data.title} ${stepKindLabel(n.type, n.data)}`.toLowerCase().includes(term);
        }),
    [nodes, query],
  );

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="small"
      title="Outline & canvas check"
      subtitle={
        issues.length === 0
          ? 'No structural issues found'
          : `${countOf(issues.length, 'issue')} detected`
      }
    >
      <div className="flex flex-col gap-3">
        <Segments<'outline' | 'lint'>
          label="Outline view"
          value={tab}
          onChange={setTab}
          options={[
            {
              value: 'outline',
              label: 'Steps',
              count: nodes.filter((n) => n.type !== 'note').length,
            },
            {
              value: 'lint',
              label: 'Checks',
              count: issues.length,
              tone: issues.some((i) => i.severity === 'error')
                ? 'bad'
                : issues.length > 0
                  ? 'warn'
                  : 'good',
            },
          ]}
        />
        {tab === 'outline' ? (
          <>
            <SearchField
              label="Filter steps"
              placeholder="Find a step…"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
            />
            <ul className="m-0 max-h-72 list-none space-y-1 overflow-y-auto p-0">
              {steps.map((node) => {
                const Icon = stepIcon(node.type, node.data);
                const nodeIssues = issues.filter((i) => i.nodeId === node.id);
                return (
                  <li key={node.id}>
                    <button
                      tabIndex={0}
                      type="button"
                      onClick={() => {
                        onSelect(node.id);
                        onClose();
                      }}
                      className={cn(
                        RADIUS_CTRL,
                        'flex w-full items-center gap-2 border border-edge bg-panel px-2.5 py-1.5 text-start hover:bg-panel2',
                      )}
                    >
                      <Icon className="size-3.5 shrink-0 text-ink3" aria-hidden="true" />
                      <span className="min-w-0 flex-1">
                        <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>
                          {node.data.title || stepKindLabel(node.type, node.data)}
                        </span>
                        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                          {stepKindLabel(node.type, node.data)}
                        </span>
                      </span>
                      {nodeIssues.length > 0 && (
                        <Chip
                          tone={nodeIssues.some((i) => i.severity === 'error') ? 'bad' : 'warn'}
                          icon={null}
                        >
                          {nodeIssues.length}
                        </Chip>
                      )}
                    </button>
                  </li>
                );
              })}
            </ul>
          </>
        ) : issues.length === 0 ? (
          <p className={cn(chromeText.sm, 'm-0 flex items-center gap-2 py-4 text-good')}>
            <CheckCircle2Icon className="size-4" aria-hidden="true" />
            All steps look healthy and connected.
          </p>
        ) : (
          <ul className="m-0 max-h-72 list-none space-y-1.5 overflow-y-auto p-0">
            {issues.map((issue) => (
              <li
                key={issue.id}
                className={cn(
                  RADIUS_CTRL,
                  'flex items-start justify-between gap-2 border px-2.5 py-2 text-xs',
                  issue.severity === 'error'
                    ? 'border-bad/40 bg-badbg/30 text-bad'
                    : 'border-warn/40 bg-warnbg/30 text-ink',
                )}
              >
                <span className="flex items-start gap-1.5">
                  <TriangleAlertIcon className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                  <span>{issue.message}</span>
                </span>
                {issue.nodeId && (
                  <button
                    tabIndex={0}
                    type="button"
                    className="shrink-0 font-semibold text-accent hover:underline"
                    onClick={() => {
                      onSelect(issue.nodeId!);
                      onClose();
                    }}
                  >
                    Jump
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </ErpDialog>
  );
}
