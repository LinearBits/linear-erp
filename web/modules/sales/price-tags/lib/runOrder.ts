import type { TextRun } from '../types';
import { inferTextDirection } from './fonts';

/** Runs laid out as one bidi isolate, and the direction their text is shaped in. */
export interface RunGroup {
  rtl: boolean;
  runs: TextRun[];
}

function groupRtl(run: TextRun, lineRtl: boolean): boolean {
  if (run.role === 'amount') return false;
  if (run.role === 'currency') return inferTextDirection(run.text) === 'rtl';
  return lineRtl;
}

/**
 * Splits a line into bidi groups, in logical order. The whole and cents of an
 * amount form one left-to-right group: numbers keep their most significant
 * digit on the left even in RTL copy, Western and Eastern Arabic digits alike.
 * A currency symbol is shaped in its own script, so "E£" never mirrors into
 * "£E". Any other run follows the line, which keeps a suffix's leading space or
 * slash between it and the amount.
 */
export function runGroups(runs: readonly TextRun[], lineRtl: boolean): RunGroup[] {
  const groups: RunGroup[] = [];
  for (const run of runs) {
    const last = groups.at(-1);
    if (run.role === 'amount' && last?.runs[0]!.role === 'amount') {
      last.runs.push(run);
    } else {
      groups.push({ rtl: groupRtl(run, lineRtl), runs: [run] });
    }
  }
  return groups;
}

/**
 * The runs in left-to-right drawing order, each with its shaping direction. An
 * RTL line mirrors its groups, so a currency placed "before" lands on the right,
 * but never reorders the runs inside a group.
 */
export function visualRuns(
  runs: readonly TextRun[],
  lineRtl: boolean,
): Array<{ run: TextRun; rtl: boolean }> {
  const groups = runGroups(runs, lineRtl);
  if (lineRtl) groups.reverse();
  return groups.flatMap((group) => group.runs.map((run) => ({ run, rtl: group.rtl })));
}
