import { AlertTriangleIcon, CheckCircle2Icon, XIcon, XCircleIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { LintIssue, ValidationReport } from '../lib/logicStudio';

/** Groups 1-based row lint issues by row number for inline highlighting in DecisionTableGrid. */
export function rowIssuesFromReport(
  report: ValidationReport | null,
): ReadonlyMap<number, readonly LintIssue[]> {
  const map = new Map<number, LintIssue[]>();
  if (!report) return map;
  for (const issue of report.issues) {
    if (issue.row <= 0) continue;
    const list = map.get(issue.row) ?? [];
    list.push(issue);
    map.set(issue.row, list);
  }
  return map;
}

/** Inline publish-readiness and `LintTable` diagnostics banner for Logic Studio. */
export function ValidationDiagnostics({
  report,
  onDismiss,
}: {
  readonly report: ValidationReport;
  readonly onDismiss: () => void;
}) {
  const problems = report.checks.filter((c) => c.status === 'fail' || c.status === 'warn');
  const hasErrors = !report.valid || report.issues.some((i) => i.severity === 'error');
  const hasWarnings = problems.length > 0 || report.issues.length > 0;

  return (
    <section
      role="status"
      aria-label="Validation diagnostics"
      className={cn(
        'rounded-[var(--radius)] border p-3',
        hasErrors
          ? 'border-bad/40 bg-badbg/35'
          : hasWarnings
            ? 'border-warn/40 bg-warnbg/35'
            : 'border-good/40 bg-goodbg/35',
      )}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-center gap-2">
          {hasErrors ? (
            <XCircleIcon aria-hidden="true" className="size-4 shrink-0 text-bad" />
          ) : hasWarnings ? (
            <AlertTriangleIcon aria-hidden="true" className="size-4 shrink-0 text-warn" />
          ) : (
            <CheckCircle2Icon aria-hidden="true" className="size-4 shrink-0 text-good" />
          )}
          <span className={cn(chromeText.sm, 'font-semibold text-ink')}>
            {hasErrors
              ? 'Publish blocked: fix validation errors below'
              : hasWarnings
                ? 'Valid with warnings'
                : 'Rule bundle valid and ready to publish'}
          </span>
        </div>
        <Btn
          size="xs"
          variant="quiet"
          aria-label="Dismiss validation diagnostics"
          icon={<XIcon aria-hidden="true" className="size-3.5" />}
          onClick={onDismiss}
        />
      </div>

      {report.issues.length > 0 && (
        <ul
          className="mt-2 mb-0 flex list-none flex-col gap-1.5 p-0"
          aria-label="Decision table lint issues"
        >
          {report.issues.map((issue, idx) => (
            <li
              key={`${issue.code}-${issue.row}-${idx}`}
              className="flex flex-wrap items-center gap-1.5 text-xs"
            >
              <Chip tone={issue.severity === 'error' ? 'bad' : 'warn'} icon={null}>
                {issue.severity === 'error' ? 'Error' : 'Warning'}
              </Chip>
              {issue.row > 0 && (
                <Chip tone="muted" icon={null}>
                  {`Row ${issue.row}`}
                </Chip>
              )}
              {issue.table && <span className="font-mono text-ink3">{issue.table}</span>}
              <span className="text-ink">{issue.message}</span>
            </li>
          ))}
        </ul>
      )}

      {problems.filter((c) => c.issues.length === 0 && c.detail).length > 0 && (
        <ul className="mt-2 mb-0 flex list-none flex-col gap-1 p-0" aria-label="Validation checks">
          {problems
            .filter((c) => c.issues.length === 0 && c.detail)
            .map((check) => (
              <li key={check.id} className="flex flex-wrap items-center gap-1.5 text-xs">
                <Chip tone={check.status === 'fail' ? 'bad' : 'warn'} icon={null}>
                  {check.status === 'fail' ? 'Failed' : 'Warning'}
                </Chip>
                <span className="font-medium text-ink">{check.label}:</span>
                <span className="text-ink2">{check.detail}</span>
              </li>
            ))}
        </ul>
      )}
    </section>
  );
}
