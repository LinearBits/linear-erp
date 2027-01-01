import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import ExpressionCanvas from './expression-canvas-slot';
import LibrarySidebar from './library-sidebar';
import { useMounted } from './use-mounted';
import { BareFrame, type ToolFrame } from '../shared/frame';
import './cron.css';
import { isValidZone } from '../epoch/time-extras';
import { isTypingTarget } from '@erp/components/pageKeys';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { CheckIcon, TriangleAlertIcon } from 'lucide-react';
import {
  bumpToken,
  FIELDS,
  FIELD_BY_ID,
  relativeTime,
  tokenIndexAt,
  tokenize,
  tzOffsetMinutes,
  type FieldId,
  type Target,
} from './cron';
import {
  AuditPanel,
  CronControls,
  ExpressionActions,
  NextRunsPanel,
  PresetsBand,
} from './CronPanels';
import { DEPLOY_TZ, useCronExports } from './useCronExports';
import { useCopyToast } from './useCopyToast';
import { useSchedule } from './useSchedule';
import { useCronRecents, useHashState } from './use-cron-url';
import { useNow, useSystemTz } from './use-zones';
import { useGridPaint, WhenItFires } from './WhenItFires';

const DEFAULT_EXPRESSION = '*/15 9-17 * * 1-5';
const DEFAULT_COMMAND = '/usr/local/bin/sync-data.sh --quiet';
const OPERATORS = 'operators: * , - /';

export default function CronStudio({ Frame = BareFrame }: { readonly Frame?: ToolFrame }) {
  const [expression, setExpression] = useState(DEFAULT_EXPRESSION);
  const [command, setCommand] = useState(DEFAULT_COMMAND);
  const [tz, setTz] = useState('');
  const [target, setTarget] = useState<Target>('unix');
  const [caret, setCaret] = useState(0);
  const [showAllRuns, setShowAllRuns] = useState(false);
  const [libraryOpen, setLibraryOpen] = useState(false); // collapsed by default
  const [history, setHistory] = useState<string[]>([]);

  const inputRef = useRef<HTMLInputElement>(null);
  const libraryToggleRef = useRef<HTMLButtonElement>(null);

  const now = useNow();

  const { systemTz, zones } = useSystemTz();
  const zone = tz && isValidZone(tz) ? tz : systemTz;

  const mounted = useMounted();

  const schedule = useSchedule({ expression, target, tz, zone, systemTz, now });
  const recents = useCronRecents({
    mounted,
    valid: schedule.valid,
    expression,
    ignore: DEFAULT_EXPRESSION,
  });
  useHashState({
    mounted,
    expression,
    target,
    tz,
    onExpression: setExpression,
    onTarget: setTarget,
    onTz: setTz,
  });
  const { parsed, effective, freq, valid, stale, shown, runs } = schedule;
  const shownMeaning = shown.meaning;

  const caretToken = useMemo(() => tokenIndexAt(expression, caret), [expression, caret]);
  const caretField: FieldId | null =
    parsed.kind === 'fields' && caretToken !== null && caretToken < 5
      ? (FIELDS[caretToken]?.id ?? null)
      : null;

  const tzDelta = useMemo(() => {
    if (!now || zone === systemTz) return null;
    const mins = tzOffsetMinutes(now, zone) - tzOffsetMinutes(now, systemTz);
    if (!mins) return null;
    const h = Math.abs(mins) / 60;
    return `your clock: ${systemTz} · ${h}h ${mins > 0 ? 'behind' : 'ahead'}`;
  }, [now, zone, systemTz]);

  // ── Actions ──

  /**
   * Every non-typing edit (preset, grid drag, arrow bump, reset) pushes the
   * value being replaced, so undo restores what you had — not what you just did.
   */
  const applyExpression = useCallback(
    (next: string) => {
      if (next === expression) return;
      setHistory((h) => [...h.slice(-49), expression]);
      setExpression(next);
    },
    [expression],
  );

  const undo = useCallback(() => {
    if (!history.length) return;
    setExpression(history[history.length - 1] ?? DEFAULT_EXPRESSION);
    setHistory(history.slice(0, -1));
  }, [history]);

  const { copied, copyFailed, toast, showToast, copy } = useCopyToast();

  const reset = useCallback(() => {
    applyExpression(DEFAULT_EXPRESSION);
    setCommand(DEFAULT_COMMAND);
    setTz('');
    setTarget('unix');
  }, [applyExpression]);

  const applyFromLibrary = useCallback(
    (expr: string) => {
      applyExpression(expr);
      inputRef.current?.focus();
    },
    [applyExpression],
  );

  // ── Mirror alignment ──

  const readCaret = useCallback(() => {
    const el = inputRef.current;
    if (el) setCaret(el.selectionStart ?? 0);
  }, []);

  const onExprChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    setExpression(e.target.value);
    setCaret(e.target.selectionStart ?? 0);
  }, []);

  /** Select a character range in the input — the canvas edits nothing directly,
   *  it just moves the caret, so the string stays the single source of truth. */
  const selectRange = useCallback((from: number, to: number) => {
    const el = inputRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(from, to);
    setCaret(from);
  }, []);

  const pickField = useCallback(
    (id: FieldId) => {
      const i = FIELDS.findIndex((f) => f.id === id);
      const tok = tokenize(expression)[i];
      if (tok) selectRange(tok.start, tok.end);
    },
    [expression, selectRange],
  );

  // ── Keyboard ──

  const bumpTerm = useCallback(
    (delta: number) => {
      if (caretToken === null || caretToken > 4 || parsed.kind !== 'fields') return false;
      const toks = tokenize(expression);
      const tok = toks[caretToken];
      if (!tok) return false;
      const meta = FIELDS[caretToken];
      if (!meta) return false;
      const next = bumpToken(tok.raw, meta, delta);
      if (next === tok.raw) return false;
      const updated = expression.slice(0, tok.start) + next + expression.slice(tok.end);
      applyExpression(updated);
      window.requestAnimationFrame(() => {
        const el = inputRef.current;
        if (el) {
          el.setSelectionRange(tok.start, tok.start + next.length);
          setCaret(tok.start);
        }
      });
      return true;
    },
    [caretToken, parsed, expression, applyExpression],
  );

  const onInputKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLInputElement>) => {
      if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
        const step = event.altKey ? 5 : 1;
        if (bumpTerm(event.key === 'ArrowUp' ? step : -step)) event.preventDefault();
        return;
      }
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'z') {
        event.preventDefault();
        undo();
      }
    },
    [bumpTerm, undo],
  );

  useEffect(() => {
    // Only modifier shortcuts are bound globally. Bare single-character keys
    // (c / g / slash) were removed: WCAG 2.1.4 requires such a shortcut to be
    // switchable, remappable, or focus-scoped, and a bare "c" also fired on
    // Cmd+C, overwriting whatever the user had actually selected.
    const onKey = (event: KeyboardEvent) => {
      if (!(event.metaKey || event.ctrlKey) || event.altKey) return;
      if (event.key.toLowerCase() !== 'z') return;
      if (event.defaultPrevented) return;
      if (isTypingTarget(event.target) || isTypingTarget(document.activeElement)) return;
      event.preventDefault();
      undo();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [undo]);

  const paint = useGridPaint({ effective, shownCounts: shown.counts, applyExpression });

  // ── Render helpers ──

  const referenceText = useMemo(() => {
    if (caretField === null) return '';
    const meta = FIELD_BY_ID[caretField];
    const alias =
      caretField === 'month'
        ? ' · JAN–DEC'
        : caretField === 'dow'
          ? ' · SUN–SAT · 7 = Sunday (non-standard)'
          : '';
    const extra = target === 'vercel' && alias ? ' · aliases not allowed' : '';
    return `${meta.label.toUpperCase()} · ${meta.min}–${meta.max}${alias} · ${OPERATORS}${extra}`;
  }, [caretField, target]);

  const nextRelative = now && runs[0] ? relativeTime(now, runs[0]) : null;
  const exports = useCronExports({
    schedule,
    expression,
    command,
    target,
    tz,
    zone,
    copy,
    showToast,
  });
  const { deployTzMismatch } = exports;

  const controls = (
    <CronControls
      target={target}
      onTargetChange={setTarget}
      tz={tz}
      onTzChange={setTz}
      systemTz={systemTz}
      zones={zones}
      libraryOpen={libraryOpen}
      libraryToggleRef={libraryToggleRef}
      onToggleLibrary={() => setLibraryOpen((v) => !v)}
      onReset={reset}
    />
  );

  return (
    <Frame actions={controls}>
      <div className="erp-dev-tools dt-cron min-h-0 flex-1 overflow-y-auto print:overflow-visible">
        <div className="shell">
          <div className="wrap">
            {deployTzMismatch ? (
              <p className="tz-note is-err">
                <TriangleAlertIcon size={12} aria-hidden="true" />
                Preview uses {zone}; select {DEPLOY_TZ} (deploy timezone) to copy a matching line
                without CRON_TZ.
              </p>
            ) : tzDelta ? (
              <p className="tz-note">
                <TriangleAlertIcon size={12} aria-hidden="true" />
                {tzDelta}
              </p>
            ) : null}

            {/* ── Band 1 — the whole reading zone is one nested canvas: the
               sentence, the typeable input (still the single source of truth),
               and the field/term/phrase structure, wired together by edges. ── */}
            <section className="read" aria-label="Expression">
              <ExpressionCanvas
                expression={expression}
                parsed={parsed}
                caretToken={caretToken}
                caret={caret}
                errorFields={schedule.errorFields}
                meaning={shownMeaning || '—'}
                stale={stale}
                invalid={!valid}
                copied={copied === 'expression'}
                io={{
                  inputRef,
                  onChange: onExprChange,
                  onKeyDown: onInputKeyDown,
                  onCaret: readCaret,
                  onCopy: exports.copyExpression,
                }}
                onPickField={pickField}
              />

              <p className="reference" id="expr-reference">
                {referenceText}
              </p>

              <ExpressionActions
                valid={valid}
                never={freq.never}
                nextRelative={nextRelative}
                copied={copied}
                copyFailed={copyFailed}
                snippetBlocked={exports.snippetBlocked}
                deployTzMismatch={deployTzMismatch}
                deployTz={DEPLOY_TZ}
                targetLabel={exports.targetLabel}
                onCopyExpression={exports.copyExpression}
                onCopyLine={exports.copyCrontabLine}
                onCopySnippet={exports.copyPlatformSnippet}
              />
            </section>

            {/* ── Band 2 — grid, ledger, audit ── */}
            <div className="panels">
              <PanelBoundary what="the week grid" resetKeys={[effective, zone]}>
                <WhenItFires schedule={schedule} paint={paint} zone={zone} />
              </PanelBoundary>

              <div className="side">
                <PanelBoundary what="the checks" resetKeys={[effective, zone, target]}>
                  <AuditPanel checks={schedule.checks} onShowEvidence={paint.showEvidence} />
                </PanelBoundary>
                <PanelBoundary what="the next runs" resetKeys={[effective, zone]}>
                  <NextRunsPanel
                    schedule={schedule}
                    now={now}
                    zone={zone}
                    showAll={showAllRuns}
                    onShowAll={() => setShowAllRuns(true)}
                  />
                </PanelBoundary>
              </div>
            </div>

            {/* ── Band 3 — presets ── */}
            <PresetsBand expression={expression} onApply={applyExpression} />
          </div>

          <LibrarySidebar
            open={libraryOpen}
            onClose={() => {
              setLibraryOpen(false);
              libraryToggleRef.current?.focus();
            }}
            expression={expression}
            valid={valid}
            recents={recents}
            canExport={runs.length > 0}
            onApply={applyFromLibrary}
            onShare={exports.shareLink}
            onDownloadIcs={exports.downloadIcs}
            onCopyRuns={exports.copyRunsList}
            copyRunsBlocked={deployTzMismatch}
            copyRunsBlockedTitle={`Deploy timezone is ${DEPLOY_TZ}`}
          />

          <div className="toast" role="status" aria-live="polite" data-print="hide">
            {toast ? (
              <>
                <CheckIcon size={15} aria-hidden="true" />
                {toast}
              </>
            ) : null}
          </div>
        </div>
      </div>
    </Frame>
  );
}
