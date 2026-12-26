import { Chip, cn } from '@linearbits/sdk/ui';
import type { DataTableColumn } from '@erp/components/DataTable';
import { ToneDot } from '@erp/components/ToneDot';
import {
  ASSIGNMENT_STATES,
  assignmentRoleLabel,
  assignmentState,
  branchCount,
  type AssignmentRow,
} from '../lib/assignments';
import { When } from './When';

/**
 * The role, company, state and end-day columns every assignment table shows;
 * `leading` makes the role the row's bold first cell.
 */
export function assignmentColumns(
  now: Date,
  { leading = false }: { readonly leading?: boolean } = {},
): DataTableColumn<AssignmentRow>[] {
  return [
    {
      key: 'role',
      header: 'Role',
      render: (row) => (
        <span className="flex flex-wrap items-center gap-1.5">
          <span className={cn('text-ink', leading && 'font-medium')}>
            {assignmentRoleLabel(row)}
          </span>
          {row.roleId && (
            <Chip tone="accent" icon={null}>
              Custom
            </Chip>
          )}
          {row.warehouseIds.length > 0 && (
            <Chip tone="muted" icon={null}>
              {branchCount(row.warehouseIds.length)}
            </Chip>
          )}
        </span>
      ),
    },
    {
      key: 'company',
      header: 'Company',
      render: (row) =>
        row.companyName ||
        (row.companyId ? 'One company' : <span className="text-ink3">Every company</span>),
    },
    {
      key: 'state',
      header: 'State',
      render: (row) => {
        const state = assignmentState(row, now);
        return (
          <span className="inline-flex items-center gap-1.5">
            <ToneDot tone={ASSIGNMENT_STATES[state].tone} />
            {ASSIGNMENT_STATES[state].label}
          </span>
        );
      },
    },
    { key: 'ends', header: 'Ends', render: (row) => <When value={row.expiresAt} /> },
  ];
}
