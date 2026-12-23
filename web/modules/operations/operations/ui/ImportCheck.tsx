import { useMemo } from 'react';
import { CheckCircle2Icon, FileSpreadsheetIcon, TriangleAlertIcon, UploadIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { KpiRow } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { StatTile } from '@erp/components/charts/StatParts';
import type { ImportTarget } from '../lib/importCatalog';
import { mappedColumn, type ColumnMapping, type ImportPlan } from '../lib/importPlan';
import { IssueTable } from './ImportOutcome';

const PREVIEW_ROWS = 8;

/**
 * Step three of the import: how many rows are ready and how many have
 * problems, the first ready rows as they will be sent, and the go button.
 */
export function ImportCheck({
  target,
  fileName,
  rowsInFile,
  mapping,
  plan,
  onBack,
  onStart,
}: {
  readonly target: ImportTarget;
  readonly fileName: string;
  readonly rowsInFile: number;
  readonly mapping: ColumnMapping;
  readonly plan: ImportPlan;
  readonly onBack: () => void;
  readonly onStart: () => void;
}) {
  const columns = useMemo<DataTableColumn<Record<string, unknown>>[]>(
    () =>
      target.fields
        .filter((f) => mappedColumn(mapping, f.key) !== null)
        .map((field) => {
          const numeric = field.type === 'number' || field.type === 'integer';
          return {
            key: field.key,
            header: field.label,
            align: numeric ? 'right' : 'left',
            render: (row) => {
              const value = row[field.key];
              if (value === undefined) return <span className="text-ink3">—</span>;
              return numeric ? <span className="erp-num">{String(value)}</span> : String(value);
            },
          };
        }),
    [target.fields, mapping],
  );
  const ready = plan.records.length;
  const previewed = Math.min(PREVIEW_ROWS, ready);

  return (
    <>
      <KpiRow label="Import check" essential>
        <StatTile
          label="Rows in file"
          value={formatCount(rowsInFile)}
          hint={fileName}
          icon={FileSpreadsheetIcon}
        />
        <StatTile
          label="Ready"
          value={formatCount(ready)}
          hint="Will be imported"
          icon={CheckCircle2Icon}
          tone="good"
        />
        <StatTile
          label="With problems"
          value={formatCount(plan.issues.length)}
          hint="Left out, listed below"
          icon={TriangleAlertIcon}
          tone={plan.issues.length ? 'warn' : undefined}
        />
      </KpiRow>
      <ErpSection
        id="ready-rows"
        title="Ready rows"
        count={ready}
        description={
          ready > previewed
            ? `${showingOf(previewed, ready, 'row')}: the first ones, as they will be sent.`
            : undefined
        }
        landmark
      >
        <DataTable
          label="Rows to import"
          columns={columns}
          rows={plan.records.slice(0, PREVIEW_ROWS)}
          rowKey={(_row, i) => String(plan.lines[i] ?? i)}
          empty={{
            icon: <TriangleAlertIcon />,
            title: 'No row is ready',
            hint: 'Fix the problems below in the file and upload it again.',
          }}
        />
      </ErpSection>
      {plan.issues.length > 0 && (
        <IssueTable
          id="check-issues"
          title="Rows left out"
          label="Rows with problems"
          issues={plan.issues}
        />
      )}
      <ErpToolbar
        label="Next step"
        end={
          <>
            <Btn variant="quiet" onClick={onBack}>
              Back to columns
            </Btn>
            <Btn
              variant="primary"
              disabled={ready === 0}
              icon={<UploadIcon className="size-3.5" />}
              onClick={onStart}
            >
              {`Import ${countOf(ready, 'row')}`}
            </Btn>
          </>
        }
      />
    </>
  );
}
