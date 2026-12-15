import { memo } from 'react';
import { Handle, Position, type Node, type NodeProps, type NodeTypes } from '@xyflow/react';
import { Building2 } from 'lucide-react';
import { cn, nodeText, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { ORG_LAYOUT, type OrgNode } from '../lib/orgChart';

interface OrgNodeData extends Record<string, unknown> {
  readonly node: OrgNode;
  /** On the line from the top of the chart to the selected node. */
  readonly onPath: boolean;
  /** Matches the search. */
  readonly match: boolean;
  /** Something is searched and this does not match it. */
  readonly dimmed: boolean;
  /** Department nodes: their manager's name. */
  readonly managerName?: string | undefined;
}

export type OrgFlowNode = Node<OrgNodeData, 'orgPerson' | 'orgDepartment'>;

/** Hidden, inert handles: subtrees hang from the bottom, stacked reports from the left. */
function Ports() {
  const hidden = '!pointer-events-none !min-h-0 !min-w-0 !border-0 !bg-transparent !opacity-0';
  return (
    <>
      <Handle
        id="top"
        type="target"
        position={Position.Top}
        isConnectable={false}
        className={hidden}
      />
      <Handle
        id="stack-in"
        type="target"
        position={Position.Left}
        isConnectable={false}
        className={hidden}
      />
      <Handle
        id="bottom"
        type="source"
        position={Position.Bottom}
        isConnectable={false}
        className={hidden}
      />
      <Handle
        id="stack"
        type="source"
        position={Position.Left}
        isConnectable={false}
        className={hidden}
      />
    </>
  );
}

const SIZE = { width: ORG_LAYOUT.width, height: ORG_LAYOUT.height } as const;

function frame(selected: boolean, data: OrgNodeData) {
  return cn(
    'panel-node relative flex items-center gap-2.5 overflow-hidden border bg-panel px-2.5 text-ink transition-[opacity,box-shadow] motion-reduce:transition-none',
    RADIUS_SHELL,
    selected
      ? 'border-[var(--eh)] shadow-[0_0_0_2px_var(--eh-soft)]'
      : data.onPath || data.match
        ? 'border-[var(--eh-line)]'
        : 'border-edge',
    data.dimmed && 'opacity-40',
  );
}

const PersonNode = memo(function PersonNode({ data, selected }: NodeProps<OrgFlowNode>) {
  const person = data.node.person;
  const reports = data.node.children.length;
  const status = person?.status ?? 'active';
  return (
    <div className={frame(selected, data)} style={SIZE}>
      <Ports />
      <span
        aria-hidden="true"
        data-erp-hue={hueForName(person?.name ?? '')}
        className={cn(
          'grid size-8 shrink-0 place-items-center rounded-full font-semibold',
          nodeText.xs,
          data.onPath || selected
            ? 'bg-[linear-gradient(135deg,var(--eh),var(--eh-2))] text-[var(--eh-contrast)]'
            : 'bg-[var(--eh-soft-2)] text-[var(--eh-ink)]',
        )}
      >
        {initialsOf(person?.name ?? '?')}
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(nodeText.sm, 'block truncate font-semibold')}>{person?.name}</span>
        <span className={cn(nodeText.xs, 'block truncate text-ink3')}>
          {person?.title || 'No job title'}
        </span>
        <span className={cn(nodeText.xs, 'flex min-w-0 items-center gap-1.5 text-ink3')}>
          {reports > 0 && (
            <span className="font-medium text-[var(--eh-ink)]">{countOf(reports, 'report')}</span>
          )}
          {status !== 'active' && (
            <span className={status === 'on_leave' ? 'text-warn' : 'text-ink2'}>
              {humanize(status)}
            </span>
          )}
        </span>
      </span>
    </div>
  );
});

const DepartmentNode = memo(function DepartmentNode({ data, selected }: NodeProps<OrgFlowNode>) {
  const department = data.node.department;
  const headcount = data.node.headcount ?? 0;
  return (
    <div className={frame(selected, data)} style={SIZE}>
      <Ports />
      <span
        aria-hidden="true"
        className="absolute inset-y-0 start-0 w-1 bg-[linear-gradient(180deg,var(--eh),var(--eh-2))]"
      />
      <span
        aria-hidden="true"
        className={cn(
          'grid size-8 shrink-0 place-items-center bg-[var(--eh-soft)] text-[var(--eh-ink)]',
          RADIUS_SHELL,
        )}
      >
        <Building2 className="size-4" />
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(nodeText.sm, 'block truncate font-semibold')}>{department?.name}</span>
        <span className={cn(nodeText.xs, 'block truncate text-ink3')}>
          {data.managerName ? `Led by ${data.managerName}` : 'No manager set'}
        </span>
        <span className={cn(nodeText.xs, 'block font-medium text-[var(--eh-ink)]')}>
          {countOf(headcount, 'person', 'people')}
        </span>
      </span>
    </div>
  );
});

export const ORG_NODE_TYPES: NodeTypes = {
  orgPerson: PersonNode,
  orgDepartment: DepartmentNode,
};
