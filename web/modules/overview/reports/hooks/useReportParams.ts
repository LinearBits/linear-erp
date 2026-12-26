import { useCallback, useMemo, useState, type Dispatch, type SetStateAction } from 'react';
import { useSearchParams } from 'react-router-dom';
import { localIsoDay } from '@erp/kit/days';
import { withParams, type ParamPatch } from '../lib/params';
import {
  customWindowProblem,
  DEFAULT_REPORT_RANGE,
  isReportRange,
  presetWindow,
  type ReportGranularity,
  type ReportRange,
  type ReportWindow,
} from '../lib/salesReport';

export type QueryPatch = (patch: ParamPatch, how?: { readonly push?: boolean }) => void;

/**
 * The page's query string, and a way to patch it: in place by default (typing,
 * filtering), or as a new history entry with `{ push: true }` for a step the
 * back button should undo (switching the view, turning a page).
 */
export function useQueryPatch(): readonly [URLSearchParams, QueryPatch] {
  const [params, setParams] = useSearchParams();
  const update = useCallback<QueryPatch>(
    (patch, how) =>
      setParams((current) => withParams(current, patch), { replace: how?.push !== true }),
    [setParams],
  );
  return [params, update] as const;
}

export interface ReportRangeState {
  readonly params: URLSearchParams;
  readonly update: QueryPatch;
  readonly range: ReportRange;
  /** The days to report on; null while a custom range is incomplete or invalid. */
  readonly reportWindow: ReportWindow | null;
  /** The custom range being typed, applied with `applyDraft`; it takes the days a link or Back brings. */
  readonly draft: ReportWindow;
  readonly setDraft: Dispatch<SetStateAction<ReportWindow>>;
  readonly draftProblem: string | null;
  readonly pickRange: (next: ReportRange) => void;
  readonly applyDraft: () => void;
}

/**
 * The report range kept in the URL (`range`, and `from`/`to` for a custom
 * one). `reset` names the other params a new range (`onRange`) or an applied
 * custom range (`onApply`) clears.
 */
export function useReportRange(
  reset: {
    readonly onRange?: ParamPatch;
    readonly onApply?: ParamPatch;
    readonly granularity?: ReportGranularity;
  } = {},
): ReportRangeState {
  const [params, update] = useQueryPatch();
  const rawRange = params.get('range');
  const range: ReportRange = isReportRange(rawRange) ? rawRange : DEFAULT_REPORT_RANGE;
  const granularity = reset.granularity ?? 'daily';
  const today = localIsoDay();
  const from = params.get('from') ?? '';
  const to = params.get('to') ?? '';
  const [draft, setDraft] = useState<ReportWindow>(() => ({
    from: params.get('from') ?? presetWindow('30d', today).from,
    to: params.get('to') ?? today,
  }));
  const urlDays = `${from}|${to}`;
  const [draftOf, setDraftOf] = useState(urlDays);
  if (draftOf !== urlDays) {
    setDraftOf(urlDays);
    if (from || to) setDraft({ from: from || draft.from, to: to || draft.to });
  }
  const reportWindow = useMemo<ReportWindow | null>(() => {
    if (range !== 'custom') return presetWindow(range, today);
    return customWindowProblem(from, to, granularity) ? null : { from, to };
  }, [range, today, from, to, granularity]);
  const draftProblem = customWindowProblem(draft.from, draft.to, granularity);

  const pickRange = (next: ReportRange) => {
    if (next === 'custom') {
      update({ ...reset.onRange, range: 'custom', from: draft.from, to: draft.to });
    } else {
      update({
        ...reset.onRange,
        range: next === DEFAULT_REPORT_RANGE ? null : next,
        from: null,
        to: null,
      });
    }
  };

  const applyDraft = () => {
    if (!draftProblem) update({ ...reset.onApply, from: draft.from, to: draft.to });
  };

  return {
    params,
    update,
    range,
    reportWindow,
    draft,
    setDraft,
    draftProblem,
    pickRange,
    applyDraft,
  };
}
