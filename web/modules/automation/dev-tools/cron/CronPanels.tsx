import { useState, type RefObject } from 'react';
import {
  ArrowRightIcon,
  CheckIcon,
  ChevronDownIcon,
  CircleCheckIcon,
  CircleXIcon,
  CopyIcon as Copy,
  InfoIcon,
  PanelRightIcon,
  RotateCcwIcon,
  TriangleAlertIcon,
} from 'lucide-react';
import { countOf } from '@erp/kit/format';
import { CopyButton } from '@erp/components/CopyButton';
import { relativeTime, TARGETS, type Check as AuditCheck, type Target } from './cron';
import type { CopyKind } from './useCopyToast';
import { runDay, runText } from './useCronExports';
import type { Schedule } from './useSchedule';

const PRESETS = [
  { label: 'Every 15 min', expression: '*/15 * * * *' },
  { label: 'Hourly', expression: '0 * * * *' },
  { label: 'Nightly 2am', expression: '0 2 * * *' },
  { label: 'Weekdays 9:30', expression: '30 9 * * 1-5' },
  { label: 'Monthly 1st', expression: '0 4 1 * *' },
];

/** The page-header controls: target platform, schedule zone, the library and reset. */
export function CronControls({
  target,
  onTargetChange,
  tz,
  onTzChange,
  systemTz,
  zones,
  libraryOpen,
  libraryToggleRef,
  onToggleLibrary,
  onReset,
}: {
  readonly target: Target;
  readonly onTargetChange: (target: Target) => void;
  readonly tz: string;
  readonly onTzChange: (tz: string) => void;
  readonly systemTz: string;
  readonly zones: readonly string[];
  readonly libraryOpen: boolean;
  readonly libraryToggleRef: RefObject<HTMLButtonElement | null>;
  readonly onToggleLibrary: () => void;
  readonly onReset: () => void;
}) {
  return (
    <div className="erp-dev-tools dt-cron dt-cron-actions">
      <div className="bar-actions">
        <label className="select-wrap">
          <span className="sr-only">Target platform</span>
          <select
            id="cron-target-platform"
            name="cron-target"
            value={target}
            onChange={(e) => onTargetChange(e.target.value as Target)}
          >
            {TARGETS.map((t) => (
              <option key={t.id} value={t.id}>
                {t.label}
              </option>
            ))}
          </select>
          <ChevronDownIcon size={14} aria-hidden="true" />
        </label>
        <label className="select-wrap">
          <span className="sr-only">Schedule timezone</span>
          <select
            id="cron-schedule-tz"
            name="cron-tz"
            value={tz}
            onChange={(e) => onTzChange(e.target.value)}
          >
            <option value="">Your browser · {systemTz}</option>
            {zones.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </select>
          <ChevronDownIcon size={14} aria-hidden="true" />
        </label>
        <button
          tabIndex={0}
          ref={libraryToggleRef}
          className="icon-btn library-toggle"
          type="button"
          aria-expanded={libraryOpen}
          aria-controls="library"
          title="Library"
          onClick={onToggleLibrary}
        >
          <PanelRightIcon size={16} aria-hidden="true" />
          <span className="sr-only">{libraryOpen ? 'Close' : 'Open'} the library</span>
        </button>
        <button tabIndex={0} className="icon-btn" type="button" title="Reset" onClick={onReset}>
          <RotateCcwIcon size={16} aria-hidden="true" />
          <span className="sr-only">Reset to the default schedule</span>
        </button>
      </div>
    </div>
  );
}

function CopyIcon({ done }: { readonly done: boolean }) {
  return done ? <CheckIcon size={15} aria-hidden="true" /> : <Copy size={15} aria-hidden="true" />;
}

/** Under the expression: whether it fires, when next, and the three copy buttons. */
export function ExpressionActions({
  valid,
  never,
  nextRelative,
  copied,
  copyFailed,
  snippetBlocked,
  deployTzMismatch,
  deployTz,
  targetLabel,
  onCopyExpression,
  onCopyLine,
  onCopySnippet,
}: {
  readonly valid: boolean;
  readonly never: boolean;
  readonly nextRelative: string | null;
  readonly copied: CopyKind | null;
  readonly copyFailed: boolean;
  readonly snippetBlocked: boolean;
  readonly deployTzMismatch: boolean;
  readonly deployTz: string;
  readonly targetLabel: string;
  readonly onCopyExpression: () => void;
  readonly onCopyLine: () => void;
  readonly onCopySnippet: () => void;
}) {
  const status: { kind: 'fires' | 'never' | 'invalid'; label: string } = !valid
    ? { kind: 'invalid', label: "Won't parse" }
    : never
      ? { kind: 'never', label: 'Never fires' }
      : { kind: 'fires', label: 'Fires' };
  return (
    <div className="actions">
      <div className="actions-left">
        <span
          className={`chip ${status.kind === 'fires' ? 'is-ok' : status.kind === 'never' ? 'is-warn' : 'is-err'}`}
        >
          {status.kind === 'fires' ? (
            <CircleCheckIcon size={12} aria-hidden="true" />
          ) : status.kind === 'never' ? (
            <TriangleAlertIcon size={12} aria-hidden="true" />
          ) : (
            <CircleXIcon size={12} aria-hidden="true" />
          )}
          {status.label}
        </span>
        <p className="next-fire">
          {nextRelative ? (
            <>
              Next fire <span>·</span> {nextRelative}
            </>
          ) : (
            <>Next fire —</>
          )}
        </p>
      </div>

      <div className="copy-row" data-print="hide">
        <button
          tabIndex={snippetBlocked ? -1 : 0}
          className={`copy-btn is-primary ${copied === 'expression' ? 'is-done' : ''} ${copyFailed ? 'is-failed' : ''}`}
          type="button"
          disabled={snippetBlocked}
          title={snippetBlocked ? 'Fix the lint error first' : undefined}
          onClick={onCopyExpression}
        >
          <CopyIcon done={copied === 'expression'} />
          Expression
        </button>
        <button
          tabIndex={deployTzMismatch ? -1 : 0}
          className={`copy-btn ${copied === 'line' ? 'is-done' : ''}`}
          type="button"
          disabled={deployTzMismatch}
          title={deployTzMismatch ? `Deploy timezone is ${deployTz}` : undefined}
          onClick={onCopyLine}
        >
          <CopyIcon done={copied === 'line'} />
          Crontab line
        </button>
        <button
          tabIndex={snippetBlocked || deployTzMismatch ? -1 : 0}
          className={`copy-btn ${copied === 'snippet' ? 'is-done' : ''}`}
          type="button"
          disabled={snippetBlocked || deployTzMismatch}
          title={
            snippetBlocked
              ? 'Fix the lint error first'
              : deployTzMismatch
                ? `Deploy timezone is ${deployTz}`
                : undefined
          }
          onClick={onCopySnippet}
        >
          <CopyIcon done={copied === 'snippet'} />
          {targetLabel}
        </button>
      </div>
    </div>
  );
}

/** "What we checked": every flagged audit check with its evidence and docs, then the passes. */
export function AuditPanel({
  checks,
  onShowEvidence,
}: {
  readonly checks: Schedule['checks'];
  readonly onShowEvidence: (check: AuditCheck) => void;
}) {
  const cleanChecks = checks.filter((c) => c.level === 'pass');
  const flagged = checks.filter((c) => c.level !== 'pass');
  return (
    <section className="audit-section" aria-labelledby="audit-h">
      <div className="panel-head">
        <h2 id="audit-h">What we checked</h2>
      </div>
      <div className="audit">
        {flagged.length === 0 ? (
          <p className="audit-clean">
            <CircleCheckIcon size={14} aria-hidden="true" />
            All {countOf(checks.length, 'check')} pass.
          </p>
        ) : (
          <>
            {flagged.map((check) => (
              <div className={`audit-row is-${check.level}`} key={check.id}>
                {check.level === 'error' ? (
                  <CircleXIcon size={14} aria-hidden="true" />
                ) : check.level === 'unchecked' ? (
                  <InfoIcon size={14} aria-hidden="true" />
                ) : (
                  <TriangleAlertIcon size={14} aria-hidden="true" />
                )}
                <div>
                  <p className="audit-title">{check.title}</p>
                  <p className="audit-body">{check.body}</p>
                  {check.show?.grid?.length || check.source ? (
                    <div className="audit-actions">
                      {check.show?.grid?.length ? (
                        <button
                          tabIndex={0}
                          className="audit-show"
                          type="button"
                          onClick={() => onShowEvidence(check)}
                        >
                          Show me{' '}
                          <ArrowRightIcon
                            size={12}
                            aria-hidden="true"
                            className="rtl:-scale-x-100"
                          />
                        </button>
                      ) : null}
                      {check.source ? (
                        <a
                          className="audit-src"
                          href={check.source}
                          target="_blank"
                          rel="noreferrer"
                        >
                          docs
                        </a>
                      ) : null}
                    </div>
                  ) : null}
                </div>
              </div>
            ))}
            {cleanChecks.length ? (
              <p className="audit-rest">
                {cleanChecks.length === 1
                  ? 'The other check passes.'
                  : `All ${cleanChecks.length} other checks pass.`}
              </p>
            ) : null}
          </>
        )}
      </div>
    </section>
  );
}

/** "Next runs": the coming fire times in the schedule zone, and a run DST skips. */
export function NextRunsPanel({
  schedule,
  now,
  zone,
  showAll,
  onShowAll,
}: {
  readonly schedule: Schedule;
  readonly now: Date | null;
  readonly zone: string;
  readonly showAll: boolean;
  readonly onShowAll: () => void;
}) {
  const [compareUtc, setCompareUtc] = useState(false);
  const { runs, freq, dstSkipped } = schedule;
  const visibleRuns = showAll ? runs : runs.slice(0, 12);
  return (
    <section className="ledger-section" aria-labelledby="ledger-h">
      <div className="panel-head">
        <h2 id="ledger-h">Next runs</h2>
        <p className="panel-sub">{zone}</p>
        {zone !== 'UTC' && visibleRuns.length > 0 && (
          <button
            type="button"
            tabIndex={0}
            className="ledger-more"
            aria-pressed={compareUtc}
            onClick={() => setCompareUtc(!compareUtc)}
          >
            Compare UTC
          </button>
        )}
      </div>
      <div className="ledger">
        {!now ? (
          Array.from({ length: 12 }, (_, i) => (
            <div className="ledger-skel" key={i}>
              <span />
            </div>
          ))
        ) : visibleRuns.length ? (
          visibleRuns.map((run, i) => (
            <div className={`ledger-row ${i === 0 ? 'is-next' : ''}`} key={run.toISOString()}>
              <span className="ledger-rel">{relativeTime(now, run)}</span>
              <span className="inline-flex items-center gap-1">
                <time className="ledger-abs" dateTime={run.toISOString()}>
                  {runText(run, zone)}
                  {compareUtc && zone !== 'UTC' && (
                    <span className="block text-ink3">{runText(run, 'UTC')} UTC</span>
                  )}
                </time>
                <CopyButton
                  value={run.toISOString()}
                  label={`Copy run ${i + 1} as UTC ISO timestamp`}
                />
              </span>
            </div>
          ))
        ) : (
          <p className="audit-body">
            {schedule.effective === '@reboot'
              ? 'Runs on startup. The next start time depends on the machine.'
              : freq.never
                ? freq.neverReason
                : 'Fix the expression to preview runs.'}
          </p>
        )}
        {dstSkipped && visibleRuns.length ? (
          <div className="ledger-row is-ghost">
            <span className="ledger-rel">skipped</span>
            <time className="ledger-abs" dateTime={dstSkipped.date.toISOString()}>
              {runDay(dstSkipped.date, zone)} · {String(dstSkipped.localHour).padStart(2, '0')}
              :00
            </time>
            <span className="ledger-ghost-note">
              clocks jump {String(dstSkipped.localHour).padStart(2, '0')}:00 →{' '}
              {String(dstSkipped.localHour + dstSkipped.deltaMinutes / 60).padStart(2, '0')}
              :00
            </span>
          </div>
        ) : null}
      </div>
      {runs.length > 12 && !showAll ? (
        <button
          tabIndex={0}
          className="ledger-more"
          type="button"
          onClick={onShowAll}
          data-print="hide"
        >
          Show all {countOf(runs.length, 'run')}
        </button>
      ) : null}
    </section>
  );
}

/** Band 3: one-click starting schedules. */
export function PresetsBand({
  expression,
  onApply,
}: {
  readonly expression: string;
  readonly onApply: (expression: string) => void;
}) {
  return (
    <section aria-labelledby="presets-h" data-print="hide">
      <h2 className="sr-only" id="presets-h">
        Presets
      </h2>
      <div className="presets">
        {PRESETS.map((preset) => (
          <button
            tabIndex={0}
            key={preset.expression}
            type="button"
            className={`preset ${expression === preset.expression ? 'is-active' : ''}`}
            aria-pressed={expression === preset.expression}
            onClick={() => {
              onApply(preset.expression);
            }}
          >
            <b>{preset.label}</b>
            <code>{preset.expression}</code>
          </button>
        ))}
      </div>
    </section>
  );
}
