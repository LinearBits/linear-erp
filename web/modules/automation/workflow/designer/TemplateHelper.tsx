import { useMemo, useState } from 'react';
import { BracesIcon, ChevronDownIcon, ChevronRightIcon, CopyIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, useToast } from '@linearbits/sdk/ui';
import { useAutomationCatalog } from '../lib/automationCatalog';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';
import { writeTextToClipboard } from '@erp/components/CopyButton';

interface VariableChip {
  readonly label: string;
  readonly expr: string;
}

interface VariableGroup {
  readonly title: string;
  readonly items: readonly VariableChip[];
}

function collectAncestors(nodeId: string, edges: readonly WorkflowEdge[]): Set<string> {
  const seen = new Set<string>();
  const queue = [nodeId];
  while (queue.length > 0) {
    const cur = queue.shift()!;
    for (const edge of edges) {
      if (edge.target === cur && !seen.has(edge.source)) {
        seen.add(edge.source);
        queue.push(edge.source);
      }
    }
  }
  return seen;
}

/**
 * Schema-driven variable helper inside the Step Inspector. Walks upstream edges
 * to list live trigger variables and outputs from upstream rules, decision
 * tables, edge functions, and module actions with one-click copy.
 */
export function TemplateHelper({
  nodeId,
  nodes,
  edges,
}: {
  readonly nodeId: string;
  readonly nodes: readonly WorkflowNode[];
  readonly edges: readonly WorkflowEdge[];
}) {
  const [open, setOpen] = useState(false);
  const toast = useToast();
  const catalog = useAutomationCatalog();

  const groups = useMemo<VariableGroup[]>(() => {
    const out: VariableGroup[] = [
      {
        title: 'Trigger & context',
        items: [
          { label: 'Record ID', expr: '{{entity.id}}' },
          { label: 'Record status', expr: '{{entity.status}}' },
          { label: 'Record name', expr: '{{entity.name}}' },
          { label: 'Actor name', expr: '{{user.name}}' },
          { label: 'Actor email', expr: '{{user.email}}' },
          { label: 'Workspace', expr: '{{tenant.name}}' },
        ],
      },
    ];
    const ancestors = collectAncestors(nodeId, edges);
    for (const n of nodes) {
      if (!ancestors.has(n.id) || n.type === 'trigger' || n.type === 'note') continue;
      const title = n.data.title || n.id;
      const prefix = `node["${n.id}"].outputs`;
      if (n.type === 'action' && n.data.actionType === 'business_rule') {
        const ruleKey = String(n.data.params?.['ruleKey'] ?? '').trim();
        const rule = catalog.data?.rules.find((r) => r.key === ruleKey);
        const items: VariableChip[] = (rule?.outputProperties ?? []).map((prop) => ({
          label: `output.${prop}`,
          expr: `{{ ${prefix}.output.${prop} }}`,
        }));
        items.push({ label: 'source', expr: `{{ ${prefix}.source }}` });
        out.push({ title: `${title} (rule)`, items });
      } else if (n.type === 'action' && n.data.actionType === 'decision_table') {
        const tableId = String(n.data.params?.['tableId'] ?? '').trim();
        const tbl = catalog.data?.decisionTables.find((t) => t.id === tableId);
        const items: VariableChip[] = (tbl?.outputs ?? []).map((c) => ({
          label: `output.${c.field}`,
          expr: `{{ ${prefix}.output.${c.field} }}`,
        }));
        if (items.length === 0) items.push({ label: 'output', expr: `{{ ${prefix}.output }}` });
        out.push({ title: `${title} (table)`, items });
      } else if (n.type === 'action' && n.data.actionType === 'edge_function') {
        out.push({
          title: `${title} (edge fn)`,
          items: [
            { label: 'result', expr: `{{ ${prefix}.result }}` },
            { label: 'scriptSha256', expr: `{{ ${prefix}.scriptSha256 }}` },
            { label: 'source', expr: `{{ ${prefix}.source }}` },
          ],
        });
      } else if (
        n.type === 'action' &&
        (n.data.actionType === 'record_action' ||
          n.data.actionType === 'create_record' ||
          n.data.actionType === 'update_record')
      ) {
        out.push({
          title: `${title} (record)`,
          items: [
            { label: 'record.id', expr: `{{ ${prefix}.record.id }}` },
            { label: 'status', expr: `{{ ${prefix}.status }}` },
            { label: 'result', expr: `{{ ${prefix}.result }}` },
          ],
        });
      }
    }
    return out;
  }, [nodeId, nodes, edges, catalog.data]);

  const copy = (expr: string) => {
    void writeTextToClipboard(expr).then((ok) =>
      ok ? toast.push(`Copied ${expr}`, 'success') : toast.push(expr, 'info'),
    );
  };

  return (
    <div className={cn(RADIUS_CTRL, 'border border-edge bg-panel2/60')}>
      <button
        tabIndex={0}
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className={cn(
          focusRing,
          chromeText.xs,
          'flex w-full items-center gap-1.5 px-2.5 py-2 font-medium text-ink2 hover:text-ink',
        )}
      >
        <BracesIcon aria-hidden="true" className="size-3.5 text-accent" />
        <span className="flex-1 text-start">Available variables</span>
        {open ? (
          <ChevronDownIcon aria-hidden="true" className="size-3.5" />
        ) : (
          <ChevronRightIcon aria-hidden="true" className="size-3.5" />
        )}
      </button>
      {open && (
        <div className="flex flex-col gap-2 border-t border-edge p-2">
          {groups.map((group) => (
            <div key={group.title} className="flex flex-col gap-1">
              <div className={cn(chromeText.xs, 'font-medium text-ink3')}>{group.title}</div>
              <div className="flex flex-wrap gap-1">
                {group.items.map((item) => (
                  <button
                    tabIndex={0}
                    key={item.expr}
                    type="button"
                    title={item.expr}
                    onClick={() => copy(item.expr)}
                    className={cn(
                      focusRing,
                      RADIUS_CTRL,
                      'inline-flex items-center gap-1 border border-edge bg-panel px-1.5 py-0.5 font-mono text-[12px] text-ink hover:border-accent hover:text-accent',
                    )}
                  >
                    <CopyIcon aria-hidden="true" className="size-2.5 opacity-60" />
                    {item.label}
                  </button>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
