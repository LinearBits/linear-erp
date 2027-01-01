import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { ensureReactFlowCssLoaded } from '@/shell/erpHostSeam';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { FIELDS } from './cron';
import { useMounted } from './use-mounted';
import type { ExpressionCanvasProps } from './expression-graph';

/**
 * The stage that holds the whole reading zone as a nested canvas: the meaning
 * sentence, the typeable expression input, and the field/term/phrase structure.
 *
 * The canvas is code-split behind a dynamic import so `@xyflow/react` never
 * reaches the server render — React Flow needs real DOM measurements, and
 * importing it into the SSR graph pulls in a second copy of React that breaks
 * hooks in every other component on the page.
 *
 * The fallback is not a spinner: it renders the REAL controlled input and the
 * real sentence, so the server HTML carries the expression, a paste works the
 * instant the page is interactive, and the canvas swap changes chrome — never
 * capability. A canvas that fails to load or crashes leaves the same fallback.
 * The type-only import above keeps React Flow out of this chunk.
 *
 * The host is full-bleed for measuring the wrap; the stage shrink-wraps to the
 * graph's content width so the dotted card doesn't leave empty side gutters.
 */

const ExpressionCanvas = lazy(() =>
  Promise.all([import('./expression-canvas'), ensureReactFlowCssLoaded()]).then(
    ([canvas]) => canvas,
  ),
);

/** Sentence + input + one row of field columns, plus gutters. */
const BASE_H = 200;

function Fallback(props: ExpressionCanvasProps) {
  // Destructured to plain identifiers: the ref is passed to the ref attribute,
  // never read, and the compiler's ref rule can see that only when the values
  // are not reached through the ref-bearing object in JSX.
  const { inputRef, onChange, onKeyDown, onCaret } = props.io;
  return (
    <div className="cv-fallback">
      <div
        id="meaning"
        className={`cv-meaning ${props.stale ? 'is-stale' : ''}`}
        title={props.meaning}
      >
        {props.meaning}
      </div>
      <div className={`cv-input is-fallback ${props.invalid ? 'is-invalid' : ''}`}>
        <input
          id="cron-expression-fallback"
          name="cron-expression"
          ref={inputRef}
          className="cv-ifield is-visible"
          value={props.expression}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          aria-label="Cron expression"
          aria-describedby="meaning"
          aria-invalid={props.invalid}
          placeholder="* * * * *"
          onChange={onChange}
          onKeyDown={onKeyDown}
          onKeyUp={onCaret}
          onClick={onCaret}
          onSelect={onCaret}
        />
      </div>
      <p className="cv-skeleton">{FIELDS.map((f) => f.slot).join(' · ')}</p>
    </div>
  );
}

export default function ExpressionCanvasSlot(props: ExpressionCanvasProps) {
  const mounted = useMounted();

  const [height, setHeight] = useState(BASE_H);
  const [contentW, setContentW] = useState(0);
  const onHeight = useCallback((h: number) => setHeight(Math.max(BASE_H, Math.ceil(h))), []);
  const onWidth = useCallback(
    (w: number) => setContentW((current) => (current === w ? current : w)),
    [],
  );

  // Host width is the wrap's full measure (max budget). The stage itself may be
  // narrower once the graph reports its content width.
  const [hostW, setHostW] = useState(0);
  const hostRef = useRef<HTMLDivElement | null>(null);

  const measure = useCallback(() => {
    const node = hostRef.current;
    if (!node) return;
    const next = node.clientWidth;
    setHostW((current) => (current === next ? current : next));
  }, []);

  const scheduleMeasure = useCallback(() => {
    queueMicrotask(measure);
  }, [measure]);

  useEffect(() => {
    const node = hostRef.current;
    if (!node) return;
    measure();
    const ro = new ResizeObserver(scheduleMeasure);
    ro.observe(node);
    window.addEventListener('resize', scheduleMeasure);
    document.addEventListener('visibilitychange', scheduleMeasure);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', scheduleMeasure);
      document.removeEventListener('visibilitychange', scheduleMeasure);
    };
  }, [measure, scheduleMeasure]);

  const stageW = contentW > 0 ? Math.min(hostW, contentW) : hostW;

  return (
    <div ref={hostRef} className="cv-host">
      <div
        className="cv-stage"
        role="group"
        aria-label="Expression"
        style={{
          height: `${height}px`,
          width: stageW > 0 ? `${stageW}px` : '100%',
        }}
      >
        {mounted && hostW > 0 ? (
          <PanelBoundary what="the expression canvas" fallback={() => <Fallback {...props} />}>
            <Suspense fallback={<Fallback {...props} />}>
              <ExpressionCanvas
                {...props}
                onHeight={onHeight}
                onWidth={onWidth}
                stageW={stageW || hostW}
                stageH={height}
              />
            </Suspense>
          </PanelBoundary>
        ) : (
          <Fallback {...props} />
        )}
      </div>
    </div>
  );
}
