import { useCallback } from 'react';
import { countOf, formatDate, formatTime } from '@erp/kit/format';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import { crontabLine, makeIcs, snippetFor, TARGETS, type Target } from './cron';
import type { CopyKind } from './useCopyToast';
import type { Schedule } from './useSchedule';

/** Timezone server-side cron runs in (Railway / production deploy). Preview must match to copy. */
export const DEPLOY_TZ = 'UTC';

/** A run's day in the schedule zone: "Mon, Nov 30". */
export function runDay(at: Date, zone: string): string {
  return formatDate(at, { year: false, weekday: 'short', timeZone: zone });
}

/** A run in the schedule zone on a 24-hour clock: "Mon, Nov 30 · 14:05". */
export function runText(at: Date, zone: string): string {
  return `${runDay(at, zone)} · ${formatTime(at, { hourCycle: 'h23', timeZone: zone })}`;
}

/**
 * Everything the page hands out: the expression, the crontab line, the
 * platform snippet, the next-runs list, a share link and an .ics file. Copies
 * that would mislead (a lint error, a preview zone that is not the deploy
 * zone) are refused with a toast instead.
 */
export function useCronExports({
  schedule,
  expression,
  command,
  target,
  tz,
  zone,
  copy,
  showToast,
}: {
  readonly schedule: Schedule;
  readonly expression: string;
  readonly command: string;
  readonly target: Target;
  readonly tz: string;
  readonly zone: string;
  readonly copy: (text: string, kind: CopyKind) => void;
  readonly showToast: (message: string) => void;
}) {
  const { effective, runs, stale, meaning, lints } = schedule;
  const shownMeaning = schedule.shown.meaning;
  const deployTzMismatch = zone !== DEPLOY_TZ;

  const shareLink = useCallback(() => {
    const params = new URLSearchParams();
    params.set('e', expression);
    if (target !== 'unix') params.set('t', target);
    if (tz) params.set('tz', tz);
    copy(`${window.location.origin}${window.location.pathname}#${params.toString()}`, 'share');
  }, [expression, target, tz, copy]);

  const downloadIcs = useCallback(() => {
    if (!runs.length) return;
    const ics = makeIcs(runs, `Cron: ${effective}`, shownMeaning || effective);
    downloadBlob('cronform-schedule.ics', new Blob([ics], { type: 'text/calendar' }));
    showToast('Calendar downloaded');
  }, [runs, effective, shownMeaning, showToast]);

  const copyRunsList = useCallback(() => {
    if (deployTzMismatch) {
      showToast(`Preview uses ${zone}; deploy timezone is ${DEPLOY_TZ}`);
      return;
    }
    if (!runs.length) return;
    const lines = runs.map((run) => runText(run, zone));
    copy(
      `Next ${countOf(runs.length, 'run')} — ${effective} (${zone})\n${lines.join('\n')}`,
      'runs',
    );
  }, [runs, effective, zone, copy, deployTzMismatch, showToast]);

  const snippet = snippetFor(target, effective, command, zone);
  const snippetBlocked = lints.some((l) => l.level === 'error');
  const targetLabel = TARGETS.find((t) => t.id === target)?.label ?? 'Unix cron';

  const copyExpression = useCallback(() => {
    if (snippetBlocked) {
      showToast('Fix the lint error first');
      return;
    }
    copy(expression, 'expression');
  }, [copy, expression, snippetBlocked, showToast]);

  const copyCrontabLine = useCallback(() => {
    if (deployTzMismatch) {
      showToast(`Preview uses ${zone}; deploy timezone is ${DEPLOY_TZ}`);
      return;
    }
    copy(crontabLine(effective, command, zone, stale ? undefined : (meaning ?? undefined)), 'line');
  }, [copy, effective, command, zone, stale, meaning, deployTzMismatch, showToast]);

  const copyPlatformSnippet = useCallback(() => {
    if (snippetBlocked) {
      showToast('Fix the lint error first');
      return;
    }
    if (deployTzMismatch) {
      showToast(`Preview uses ${zone}; deploy timezone is ${DEPLOY_TZ}`);
      return;
    }
    copy(snippet, 'snippet');
  }, [copy, snippet, snippetBlocked, deployTzMismatch, zone, showToast]);

  return {
    deployTzMismatch,
    snippetBlocked,
    targetLabel,
    shareLink,
    downloadIcs,
    copyRunsList,
    copyExpression,
    copyCrontabLine,
    copyPlatformSnippet,
  };
}
