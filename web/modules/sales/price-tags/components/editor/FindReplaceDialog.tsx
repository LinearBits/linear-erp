import { useEffect, useId, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent as ReactKeyboardEvent, RefObject } from 'react';
import {
  CaseSensitiveIcon,
  CornerDownLeftIcon,
  ReplaceIcon,
  ReplaceAllIcon,
  TextSearchIcon,
  Undo2Icon,
  WholeWordIcon,
  XIcon,
} from 'lucide-react';
import { findInNodes } from '../../lib/findReplace';
import type { FindHit, FindOptions } from '../../lib/findReplace';
import { useModalDialog } from '../../hooks/useModalDialog';
import { useProjectStore } from '../../store/projectStore';
import { tooltipProps } from '../app/useTooltip';
import { IconButton, Segmented } from '../inspector/controls';
import { ELEMENT_ICONS, SHAPE_ICONS } from '../inspector/ElementInspectorShared';
import { elementDisplayName } from '../inspector/inspectorMath';
import '../inspector/inspector.css';
import {
  countMatches,
  currentDesignId,
  effectiveScope,
  FIND_TOGGLE_SHORTCUTS,
  findToggleFor,
  matchSummary,
  noMatchCopy,
  replaceableDesigns,
  replaceableMatches,
  replaceSummary,
  RESULT_ROW_LIMIT,
  scopeTarget,
  snippetParts,
  tokenNote,
  type FindScope,
} from './findReplaceModel';
import { detectShortcutPlatform, formatShortcut } from './editorChrome';
import './studioTools.css';
import type { JSX } from 'react';

const PLATFORM = detectShortcutPlatform();
const TOGGLE_SHORTCUTS = FIND_TOGGLE_SHORTCUTS[PLATFORM];

const SCOPE_OPTIONS = [
  { value: 'design', label: 'This design' },
  { value: 'project', label: 'All designs' },
] as const;

interface FindReplaceDialogProps {
  open: boolean;
  onClose(): void;
  onGoTo(nodeId: string, elementId: string): void;
}

interface Notice {
  text: string;
  /** History depth right after the replace, so Undo only reverts that step. */
  historyDepth: number;
}

export function FindReplaceDialog({
  open,
  onClose,
  onGoTo,
}: FindReplaceDialogProps): JSX.Element | null {
  const [query, setQuery] = useState('');
  const [replacement, setReplacement] = useState('');
  const [matchCase, setMatchCase] = useState(false);
  const [wholeWord, setWholeWord] = useState(false);
  const [scope, setScope] = useState<FindScope>('design');
  const [notice, setNotice] = useState<Notice | null>(null);
  const findRef = useRef<HTMLInputElement>(null);
  const dialogRef = useModalDialog<HTMLDivElement>(open, onClose, findRef);

  useEffect(() => {
    if (!open) return;
    setNotice(null);
    const frame = window.requestAnimationFrame(() =>
      window.requestAnimationFrame(() => findRef.current?.select()),
    );
    return () => window.cancelAnimationFrame(frame);
  }, [open]);

  useEffect(() => setNotice(null), [query, replacement, matchCase, wholeWord, scope]);

  if (!open) return null;

  return (
    <FindReplacePanel
      dialogRef={dialogRef}
      findRef={findRef}
      query={query}
      replacement={replacement}
      matchCase={matchCase}
      wholeWord={wholeWord}
      scope={scope}
      notice={notice}
      onQueryChange={setQuery}
      onReplacementChange={setReplacement}
      onMatchCaseChange={setMatchCase}
      onWholeWordChange={setWholeWord}
      onScopeChange={setScope}
      onNotice={setNotice}
      onClose={onClose}
      onGoTo={onGoTo}
    />
  );
}

export interface FindReplacePanelProps {
  dialogRef: RefObject<HTMLDivElement | null>;
  findRef: RefObject<HTMLInputElement | null>;
  query: string;
  replacement: string;
  matchCase: boolean;
  wholeWord: boolean;
  scope: FindScope;
  notice: Notice | null;
  onQueryChange(next: string): void;
  onReplacementChange(next: string): void;
  onMatchCaseChange(next: boolean): void;
  onWholeWordChange(next: boolean): void;
  onScopeChange(next: FindScope): void;
  onNotice(next: Notice | null): void;
  onClose(): void;
  onGoTo(nodeId: string, elementId: string): void;
}

export function FindReplacePanel({
  dialogRef,
  findRef,
  query,
  replacement,
  matchCase,
  wholeWord,
  scope,
  notice,
  onQueryChange,
  onReplacementChange,
  onMatchCaseChange,
  onWholeWordChange,
  onScopeChange,
  onNotice,
  onClose,
  onGoTo,
}: FindReplacePanelProps): JSX.Element {
  const nodes = useProjectStore((state) => state.nodes);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const historyDepth = useProjectStore((state) => state.past.length);
  const futureDepth = useProjectStore((state) => state.future.length);
  const resultsRef = useRef<HTMLDivElement>(null);
  const baseId = useId();
  const titleId = `${baseId}-title`;
  const statusId = `${baseId}-status`;
  const findId = `${baseId}-find`;
  const replaceId = `${baseId}-replace`;

  const designId = useMemo(
    () => currentDesignId({ editingLabelId, nodes }),
    [editingLabelId, nodes],
  );
  const activeScope = effectiveScope(scope, designId);
  const options = useMemo<FindOptions>(
    () => ({ query, matchCase, wholeWord }),
    [query, matchCase, wholeWord],
  );
  const target = useMemo(() => scopeTarget(activeScope, designId), [activeScope, designId]);
  const result = useMemo(() => findInNodes(nodes, options, target), [nodes, options, target]);
  const groups = useMemo(() => {
    let start = 0;
    return result.designs.map((design) => {
      const group = { design, start };
      start += design.hits.length;
      return group;
    });
  }, [result]);
  const firstHit = result.designs[0]?.hits[0];
  const canReplaceAll = replaceableMatches(result) > 0;
  const shownRows = Math.min(result.elementCount, RESULT_ROW_LIMIT);
  const warning = tokenNote(result.tokenMatches);
  const emptyCopy = noMatchCopy({
    query,
    scope: activeScope,
    matchCase,
    wholeWord,
    replaced: notice !== null && notice.historyDepth >= 0,
    designCount: nodes.length,
  });
  const canUndo = notice !== null && historyDepth === notice.historyDepth && futureDepth === 0;

  const status = notice?.text ?? (query === '' ? '' : matchSummary(result, activeScope));

  const focusAfterReplace = (rowIndex: number) => {
    window.requestAnimationFrame(() => {
      const list = resultsRef.current;
      const next =
        list?.querySelector<HTMLElement>(
          `[data-find-row="${rowIndex}"] [data-find-action="replace"]:not(:disabled)`,
        ) ??
        list?.querySelector<HTMLElement>(
          `[data-find-row="${rowIndex - 1}"] [data-find-action="replace"]:not(:disabled)`,
        );
      (next ?? findRef.current)?.focus();
    });
  };

  const replaceHit = (hit: FindHit, rowIndex: number) => {
    const store = useProjectStore.getState();
    const replaced = store.replaceText(options, replacement, {
      nodeIds: [hit.nodeId],
      elementIds: [hit.elementId],
    });
    onNotice({
      text:
        replaced === 0
          ? 'Nothing to replace'
          : `Replaced ${countMatches(replaced)} in ${elementDisplayName(hit.element)}.`,
      historyDepth: replaced === 0 ? -1 : useProjectStore.getState().past.length,
    });
    focusAfterReplace(rowIndex);
  };

  const replaceAll = () => {
    if (!canReplaceAll) return;
    const designs = replaceableDesigns(result);
    const replaced = useProjectStore.getState().replaceText(options, replacement, target);
    onNotice({
      text: replaceSummary(replaced, designs),
      historyDepth: replaced === 0 ? -1 : useProjectStore.getState().past.length,
    });
    window.requestAnimationFrame(() => findRef.current?.focus());
  };

  const undoReplace = () => {
    useProjectStore.getState().undo();
    onNotice({
      text: 'Replacement undone.',
      historyDepth: -1,
    });
    window.requestAnimationFrame(() => findRef.current?.focus());
  };

  const handleToggleKeys = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const toggle = findToggleFor(event, PLATFORM);
    if (toggle === null) return;
    event.preventDefault();
    if (toggle === 'matchCase') onMatchCaseChange(!matchCase);
    else onWholeWordChange(!wholeWord);
  };

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog find-replace"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        onKeyDown={handleToggleKeys}
      >
        <div className="dialog__header">
          <h2 id={titleId}>Find and replace</h2>
          <button
            type="button"
            className="dialog__close"
            onClick={onClose}
            aria-label="Close find and replace"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} />
          </button>
        </div>
        <div className="find-replace__form">
          <div className="field find-replace__field">
            <label htmlFor={findId}>Find</label>
            <span className="find-replace__input">
              <input
                ref={findRef}
                id={findId}
                type="text"
                value={query}
                placeholder="Text, {token} or barcode value"
                autoComplete="off"
                spellCheck={false}
                dir="auto"
                aria-describedby={statusId}
                aria-keyshortcuts="Enter"
                onChange={(event) => onQueryChange(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key !== 'Enter' || event.nativeEvent.isComposing) return;
                  event.preventDefault();
                  if (firstHit) onGoTo(firstHit.nodeId, firstHit.elementId);
                }}
              />
              <span className="find-replace__toggles">
                <IconButton
                  title="Match case"
                  shortcut={TOGGLE_SHORTCUTS.matchCase}
                  active={matchCase}
                  onClick={() => onMatchCaseChange(!matchCase)}
                >
                  <CaseSensitiveIcon size={16} />
                </IconButton>
                <IconButton
                  title="Whole word"
                  shortcut={TOGGLE_SHORTCUTS.wholeWord}
                  active={wholeWord}
                  onClick={() => onWholeWordChange(!wholeWord)}
                >
                  <WholeWordIcon size={16} />
                </IconButton>
              </span>
            </span>
          </div>
          <div className="field find-replace__field">
            <label htmlFor={replaceId}>Replace with</label>
            <input
              id={replaceId}
              type="text"
              value={replacement}
              placeholder="Leave empty to delete matches"
              autoComplete="off"
              spellCheck={false}
              dir="auto"
              aria-keyshortcuts="Enter"
              onChange={(event) => onReplacementChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key !== 'Enter' || event.nativeEvent.isComposing) return;
                event.preventDefault();
                replaceAll();
              }}
            />
          </div>
          <div className="find-replace__scope">
            {designId !== null ? (
              <Segmented
                ariaLabel="Search in"
                options={SCOPE_OPTIONS}
                value={activeScope}
                onChange={onScopeChange}
              />
            ) : (
              <span className="find-replace__scope-note">
                Searching all designs. Select a design to search only that one.
              </span>
            )}
          </div>
          <div className="find-replace__status">
            <p id={statusId} role="status" aria-live="polite">
              {status}
            </p>
            {canUndo ? (
              <button
                tabIndex={0}
                type="button"
                className="button button--small"
                onClick={undoReplace}
              >
                <Undo2Icon size={14} />
                Undo
              </button>
            ) : null}
          </div>
          {warning && notice === null ? <p className="find-replace__warning">{warning}</p> : null}
        </div>
        <div
          ref={resultsRef}
          className="dialog__body find-replace__results"
          aria-label="Matches"
          role="region"
        >
          {query === '' ? (
            <div className="find-replace__empty">
              <span className="empty-state__icon" aria-hidden="true">
                <TextSearchIcon size={18} />
              </span>
              <strong>Search text and barcode or QR values</strong>
              <span>
                Tokens such as {'{price}'} match exactly as typed. Press{' '}
                <kbd>{formatShortcut('enter', PLATFORM)}</kbd> to go to the first match.
              </span>
            </div>
          ) : result.total === 0 ? (
            <div className="find-replace__empty">
              <span className="empty-state__icon" aria-hidden="true">
                <TextSearchIcon size={18} />
              </span>
              <strong>{emptyCopy.title}</strong>
              <span>{emptyCopy.detail}</span>
            </div>
          ) : (
            groups.map(({ design, start }) => {
              if (start >= shownRows) return null;
              const headingId = `${baseId}-design-${design.nodeId}`;
              return (
                <section
                  key={design.nodeId}
                  className="find-replace__design"
                  aria-labelledby={headingId}
                >
                  <h3 id={headingId}>
                    <span className="find-replace__design-name">{design.designName}</span>
                    <span className="badge">{countMatches(design.count)}</span>
                  </h3>
                  <ul>
                    {design.hits.slice(0, shownRows - start).map((hit, offset) => {
                      const index = start + offset;
                      const element = hit.element;
                      const Icon =
                        element.type === 'shape'
                          ? SHAPE_ICONS[element.shape]
                          : ELEMENT_ICONS[element.type];
                      const name = elementDisplayName(element);
                      const flags = [
                        hit.field === 'literal'
                          ? element.type === 'qrcode'
                            ? 'QR value'
                            : 'Barcode value'
                          : null,
                        element.locked ? 'Locked' : null,
                        element.hidden ? 'Hidden' : null,
                      ].filter((flag): flag is string => flag !== null);
                      return (
                        <li key={hit.elementId} className="find-replace__hit" data-find-row={index}>
                          <span className="find-replace__icon" aria-hidden="true">
                            <Icon size={14} />
                          </span>
                          <span className="find-replace__hit-text">
                            <span className="find-replace__hit-name">
                              <strong>{name}</strong>
                              {flags.map((flag) => (
                                <span key={flag} className="badge">
                                  {flag}
                                </span>
                              ))}
                              <span className="find-replace__hit-count">
                                {countMatches(hit.ranges.length)}
                              </span>
                            </span>
                            <span className="find-replace__snippet" dir="auto">
                              {snippetParts(hit.text, hit.ranges).map((part, partIndex) =>
                                part.match ? (
                                  <mark key={partIndex}>{part.text}</mark>
                                ) : (
                                  <span key={partIndex}>{part.text}</span>
                                ),
                              )}
                            </span>
                          </span>
                          <span className="find-replace__actions">
                            <button
                              tabIndex={0}
                              type="button"
                              className="button button--small"
                              aria-label={`Go to ${name} in ${design.designName}`}
                              onClick={() => onGoTo(hit.nodeId, hit.elementId)}
                            >
                              <CornerDownLeftIcon size={14} aria-hidden="true" />
                              Go to
                            </button>
                            <button
                              tabIndex={hit.locked ? -1 : 0}
                              type="button"
                              className="button button--small"
                              data-find-action="replace"
                              aria-label={`Replace ${countMatches(hit.ranges.length)} in ${name}`}
                              title={hit.locked ? 'Unlock it to replace' : undefined}
                              disabled={hit.locked}
                              onClick={() => replaceHit(hit, index)}
                            >
                              <ReplaceIcon size={14} aria-hidden="true" />
                              Replace
                            </button>
                          </span>
                        </li>
                      );
                    })}
                  </ul>
                </section>
              );
            })
          )}
          {result.elementCount > shownRows ? (
            <p className="find-replace__more">
              Showing the first {shownRows} of {result.elementCount} elements. Replace all covers
              every
              {result.lockedMatches > 0 ? ' unlocked' : ''} match.
            </p>
          ) : null}
        </div>
        <div className="dialog__footer">
          <span className="dialog__hint">Replace all is a single undo step.</span>
          <button tabIndex={0} type="button" className="button" onClick={onClose}>
            Done
          </button>
          <button
            tabIndex={!canReplaceAll ? -1 : 0}
            type="button"
            className="button button--primary"
            disabled={!canReplaceAll}
            onClick={replaceAll}
          >
            <ReplaceAllIcon size={15} aria-hidden="true" />
            Replace all
          </button>
        </div>
      </div>
    </div>
  );
}
