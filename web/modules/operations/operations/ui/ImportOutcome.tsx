import { DownloadIcon } from 'lucide-react';
import { Btn, chromeText, cn, Meter, Notice } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { downloadCsv } from '../lib/download';
import type { ImportTarget } from '../lib/importCatalog';
import type { ImportProgress, ImportResult } from '../lib/importRun';

interface Issue {
  readonly line: number | string;
  readonly message: string;
}

const ISSUE_COLUMNS: DataTableColumn<Issue>[] = [
  {
    key: 'line',
    header: 'Line',
    align: 'right',
    render: (r) => <span className="erp-num">{r.line}</span>,
  },
  { key: 'message', header: 'Problem', render: (r) => r.message },
];

/** Shown at most, so a file of thousands of bad rows stays quick to draw. */
const MAX_ISSUES = 200;

/** Rows left out of an import, line by line, in a titled section. */
export function IssueTable({
  id,
  title,
  label,
  issues,
}: {
  readonly id: string;
  readonly title: string;
  readonly label: string;
  readonly issues: readonly Issue[];
}) {
  return (
    <ErpSection
      id={id}
      title={title}
      count={issues.length}
      description={
        issues.length > MAX_ISSUES
          ? `${showingOf(MAX_ISSUES, issues.length, 'row')}: the first ones in the file.`
          : undefined
      }
    >
      <DataTable
        label={label}
        columns={ISSUE_COLUMNS}
        rows={issues.slice(0, MAX_ISSUES)}
        rowKey={(r, i) => `${r.line}-${i}`}
        empty={{ title: 'None' }}
      />
    </ErpSection>
  );
}

/** The import as it runs, then how it went: what went in, what was left out, where to go next. */
export function ImportOutcome({
  target,
  running,
  progress,
  result,
  runError,
  onRestart,
}: {
  readonly target: ImportTarget;
  readonly running: boolean;
  readonly progress: ImportProgress | null;
  readonly result: ImportResult | null;
  readonly runError: string | null;
  readonly onRestart: () => void;
}) {
  const noun = target.label.toLowerCase();
  return (
    <ErpStack>
      {progress && (
        <ErpSection
          id="import-progress"
          title={running ? 'Importing…' : 'Import finished'}
          collapsible={false}
          padded
        >
          <ErpStack tight aria-live="polite">
            <Meter
              value={progress.total ? progress.processed / progress.total : 1}
              max={1}
              tone={running ? 'accent' : result?.status === 'completed' ? 'good' : 'warn'}
              height={8}
              label={`${formatCount(progress.processed)} of ${countOf(progress.total, 'row')} sent`}
            />
            <p className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
              {`${formatCount(progress.processed)} of ${countOf(progress.total, 'row')} sent · ${formatCount(progress.created)} imported · ${formatCount(progress.failed)} left out`}
            </p>
          </ErpStack>
        </ErpSection>
      )}
      {runError && <ErpFormError>{`The import stopped. ${runError}`}</ErpFormError>}
      {result && (
        <>
          <Notice
            badge={
              result.status === 'completed'
                ? 'Done'
                : result.status === 'partial'
                  ? 'Partly'
                  : 'Failed'
            }
            badgeTone={result.status === 'completed' ? 'success' : 'warning'}
            title={
              result.status === 'failed'
                ? 'Nothing was imported'
                : `${countOf(result.created, target.one, noun)} imported`
            }
            description={
              result.errors.length
                ? `${countOf(result.failed, 'row')} ${result.failed === 1 ? 'was left out. Fix it in the file and import just that row' : 'were left out. Fix them in the file and import just those rows'} again.`
                : 'Every row went in.'
            }
            actions={
              <span className="flex flex-wrap gap-2">
                <ButtonLink to={erpModulePath(target.list[0], target.list[1])} variant="primary">
                  {`View ${noun}`}
                </ButtonLink>
                {result.historyId && (
                  <ButtonLink
                    to={`${erpModulePath('operations', 'imports')}?record=${encodeURIComponent(result.historyId)}`}
                  >
                    Import record
                  </ButtonLink>
                )}
                {result.errors.length > 0 && (
                  <Btn
                    icon={<DownloadIcon className="size-3.5" />}
                    onClick={() =>
                      downloadCsv(
                        `${target.label} import problems`,
                        ['Line', 'Problem'],
                        result.errors.map((e) => [e.line, e.message]),
                      )
                    }
                  >
                    Problems as CSV
                  </Btn>
                )}
                <Btn variant="quiet" onClick={onRestart}>
                  Import another file
                </Btn>
              </span>
            }
          />
          {result.errors.length > 0 && (
            <IssueTable
              id="rows-left-out"
              title="Rows left out"
              label="Rows left out"
              issues={result.errors}
            />
          )}
        </>
      )}
      {!running && !result && (
        <div>
          <Btn variant="quiet" onClick={onRestart}>
            Start again
          </Btn>
        </div>
      )}
    </ErpStack>
  );
}
