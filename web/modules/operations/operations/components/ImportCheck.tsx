import { useMemo, useState } from 'react';
import {
  CheckCircle2Icon,
  FileSpreadsheetIcon,
  PencilLineIcon,
  TriangleAlertIcon,
  UploadIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Meter, Pager } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatList } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { KpiRow } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { StatTile } from '@erp/components/charts/StatParts';
import type { ImportTarget } from '../lib/importCatalog';
import { mappedColumn, type ColumnMapping, type ImportPlan } from '../lib/importPlan';
import { notesOf, rowsLeft, type ImportRun, type UploadProgress } from '../lib/importRun';
import { IssueTable } from './ImportOutcome';

const PREVIEW_ROWS = 8;

/** Where the check of the file stands: being uploaded and checked, checked, or broken off. */
export type FileCheck =
  | { readonly state: 'working'; readonly progress: UploadProgress }
  | { readonly state: 'failed'; readonly error: string }
  | { readonly state: 'ready'; readonly run: ImportRun };

/**
 * Step three of the import: what the server would do with each row, the first
 * ones that go in as they will be saved, and the go button.
 */
export function ImportCheck({
  target,
  fileName,
  mapping,
  plan,
  check,
  starting,
  startError,
  onBack,
  onRetry,
  onStart,
}: {
  readonly target: ImportTarget;
  readonly fileName: string;
  readonly mapping: ColumnMapping;
  readonly plan: ImportPlan;
  readonly check: FileCheck;
  readonly starting: boolean;
  readonly startError: string | null;
  readonly onBack: () => void;
  readonly onRetry: () => void;
  readonly onStart: () => void;
}) {
  const run = check.state === 'ready' ? check.run : null;
  const [page, setPage] = useState(0);
  const columns = useMemo<DataTableColumn<Record<string, unknown>>[]>(
    () =>
      target.fields
        .filter(
          (f) => mappedColumn(mapping, f.key) !== null && !run?.ignored_fields.includes(f.key),
        )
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
    [target.fields, mapping, run],
  );
  const goingIn = useMemo(() => {
    const out = new Set(
      (run?.notes ?? []).filter((n) => n.status !== 'to_update').map((n) => n.line),
    );
    return plan.records.flatMap((record, i) => {
      const line = plan.lines[i] ?? i + 2;
      return out.has(line) ? [] : [{ ...record, fileLine: line }];
    });
  }, [plan, run]);

  const back = (
    <Btn variant="quiet" disabled={starting} onClick={onBack}>
      Back to columns
    </Btn>
  );

  if (!run) {
    const progress = check.state === 'working' ? check.progress : null;
    const doing = progress?.doing === 'sending' ? 'Uploading the rows…' : 'Checking the rows…';
    return (
      <ErpStack>
        {check.state === 'failed' && <ErpFormError>{check.error}</ErpFormError>}
        {progress && (
          <ErpSection id="file-check" title={doing} collapsible={false} padded>
            <ErpStack tight role="status">
              <Meter
                value={progress.total ? progress.done / progress.total : 0}
                max={1}
                height={8}
                label={doing}
              />
              <p className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
                {`${formatCount(progress.done)} of ${countOf(progress.total, 'row')}. Nothing is imported yet.`}
              </p>
            </ErpStack>
          </ErpSection>
        )}
        <ErpToolbar
          label="Next step"
          end={
            <>
              {back}
              {check.state === 'failed' && (
                <Btn variant="primary" onClick={onRetry}>
                  Check again
                </Btn>
              )}
            </>
          }
        />
      </ErpStack>
    );
  }

  const { counts } = run;
  const ready = rowsLeft(run);
  const start = page * PREVIEW_ROWS;
  const ignored = run.ignored_fields.map(
    (key) => target.fields.find((f) => f.key === key)?.label ?? key,
  );
  return (
    <>
      {startError && <ErpFormError>{startError}</ErpFormError>}
      <KpiRow label="Import check" essential>
        <StatTile
          label="Rows in file"
          value={formatCount(run.total)}
          hint={fileName}
          icon={FileSpreadsheetIcon}
        />
        <StatTile
          label="To add"
          value={formatCount(counts.to_create)}
          hint={`New ${target.label.toLowerCase()}`}
          icon={CheckCircle2Icon}
          tone="good"
        />
        {run.on_match === 'update' ? (
          <StatTile
            label="To change"
            value={formatCount(counts.to_update)}
            hint={
              counts.skipped > 0 ? `${formatCount(counts.skipped)} more skipped` : 'Already there'
            }
            icon={PencilLineIcon}
          />
        ) : (
          <StatTile
            label="Skipped"
            value={formatCount(counts.skipped)}
            hint="Already there"
            icon={PencilLineIcon}
          />
        )}
        <StatTile
          label="With problems"
          value={formatCount(counts.refused)}
          hint="Left out, listed below"
          icon={TriangleAlertIcon}
          tone={counts.refused ? 'warn' : undefined}
        />
      </KpiRow>
      {ignored.length > 0 && (
        <p role="note" className={cn(chromeText.sm, 'text-warn')}>
          {`Your role cannot fill in ${formatList(ignored)}, so ${ignored.length === 1 ? 'that column is' : 'those columns are'} left out.`}
        </p>
      )}
      <ErpSection
        id="ready-rows"
        title="Rows that go in"
        count={ready}
        description={
          goingIn.length > PREVIEW_ROWS
            ? `${formatCount(start + 1)}–${formatCount(Math.min(start + PREVIEW_ROWS, goingIn.length))} of ${countOf(goingIn.length, 'row')}`
            : undefined
        }
        landmark
      >
        <DataTable
          label="Rows to import"
          columns={[
            ...columns,
            {
              key: 'fileLine',
              header: 'File line',
              align: 'right',
              render: (row) => String(row['fileLine']),
            },
          ]}
          rows={goingIn.slice(start, start + PREVIEW_ROWS)}
          rowKey={(row) => String(row['fileLine'])}
          empty={{
            icon: <TriangleAlertIcon />,
            title: 'No row goes in',
            hint: 'See the reasons below, fix the file and upload it again.',
          }}
        />
        {goingIn.length > PREVIEW_ROWS && (
          <Pager
            label="Pages of import rows"
            page={page}
            pageCount={Math.ceil(goingIn.length / PREVIEW_ROWS)}
            onPageChange={setPage}
          />
        )}
      </ErpSection>
      <IssueTable id="check-issues" title="Rows left out" issues={notesOf(run, 'refused')} />
      <IssueTable
        id="check-changes"
        title="Records that change"
        issues={notesOf(run, 'to_update')}
      />
      <IssueTable id="check-skipped" title="Rows skipped" issues={notesOf(run, 'skipped')} />
      <ErpToolbar
        label="Next step"
        end={
          <>
            {back}
            <Btn
              variant="primary"
              disabled={ready === 0 || run.status !== 'draft' || !run.mine || counts.unchecked > 0}
              loading={starting}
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
