import { useEffect, useLayoutEffect, useRef, useSyncExternalStore } from 'react';
import {
  ControlButton,
  Controls,
  getViewportForBounds,
  useReactFlow,
  useStore,
  useStoreApi,
} from '@xyflow/react';
import { LayoutTemplateIcon, MaximizeIcon, MinusIcon, PlusIcon } from 'lucide-react';
import { mmToPx } from '../../lib/units';
import { useProjectStore } from '../../store/projectStore';
import { tooltipProps } from '../app/useTooltip';
import {
  BLANK_DESIGN_PRESETS,
  MINIMAP_HIDDEN_QUERY,
  blankPresetSize,
  formatMm,
  formatZoomPercent,
  zoomBand,
} from './canvasChrome';
import {
  focusElementHit,
  requestCanvasCommand,
  requestCanvasFocus,
  subscribeCanvasCommand,
  subscribeCanvasFocus,
  type CanvasCommand,
  type CanvasFocusRequest,
} from './canvasFocus';
import { detectShortcutPlatform, formatShortcut } from '../editor/editorChrome';

const PLATFORM = detectShortcutPlatform();

/**
 * Publishes the viewport zoom as a CSS variable (and a density band) on the
 * flow root without re-rendering React, so node-space chrome can divide by it
 * and stay one screen pixel wide at any zoom.
 */
export function useZoomCssVariable() {
  const storeApi = useStoreApi();
  useEffect(() => {
    let lastZoom = Number.NaN;
    let lastNode: HTMLElement | null = null;
    const apply = () => {
      const { transform, domNode } = storeApi.getState();
      const zoom = transform[2];
      if (!domNode || (zoom === lastZoom && domNode === lastNode)) return;
      lastZoom = zoom;
      lastNode = domNode;
      domNode.style.setProperty('--pt-canvas-zoom', String(zoom));
      domNode.dataset.zoomBand = zoomBand(zoom);
    };
    apply();
    return storeApi.subscribe(apply);
  }, [storeApi]);
}

function subscribeMinimapHidden(onChange: () => void): () => void {
  if (typeof window.matchMedia !== 'function') return () => undefined;
  const query = window.matchMedia(MINIMAP_HIDDEN_QUERY);
  query.addEventListener('change', onChange);
  return () => query.removeEventListener('change', onChange);
}

function minimapHiddenNow(): boolean {
  return typeof window.matchMedia === 'function' && window.matchMedia(MINIMAP_HIDDEN_QUERY).matches;
}

/** Whether the viewport is narrow enough for canvas.css to hide the minimap. */
export function useMinimapHidden(): boolean {
  return useSyncExternalStore(subscribeMinimapHidden, minimapHiddenNow, () => false);
}

const FOCUS_WAIT_FRAMES = 90;
type Padding = Parameters<typeof getViewportForBounds>[5];

/**
 * Brings a requested design into view at a readable zoom and focuses the
 * element's hit box. Bounds come from the design size, so a design that
 * onlyRenderVisibleElements never measured still frames correctly; a freshly
 * mounted canvas first finishes sizing and its own initial fit.
 */
export function useCanvasFocusRequests(padding: Padding) {
  const storeApi = useStoreApi();
  const { setViewport } = useReactFlow();
  useEffect(() => {
    let frame = 0;
    let waiting: CanvasFocusRequest | null = null;
    const unsubscribe = subscribeCanvasFocus((request) => {
      const { nodeId, elementId } = request;
      window.cancelAnimationFrame(frame);
      waiting = request;
      let waited = 0;
      const attempt = () => {
        const { width, height, minZoom, panZoom, fitViewQueued } = storeApi.getState();
        const ready = width > 0 && height > 0 && panZoom && !fitViewQueued;
        if (!ready && waited < FOCUS_WAIT_FRAMES) {
          waited += 1;
          frame = window.requestAnimationFrame(attempt);
          return;
        }
        waiting = null;
        const node = useProjectStore.getState().nodes.find((entry) => entry.id === nodeId);
        if (!node || width === 0 || height === 0) return;
        const viewport = getViewportForBounds(
          {
            x: node.position.x,
            y: node.position.y,
            width: mmToPx(node.data.size.widthMm),
            height: mmToPx(node.data.size.heightMm),
          },
          width,
          height,
          minZoom,
          2,
          padding,
        );
        void setViewport(viewport, { duration: 300 }).then(() => {
          if (elementId) frame = window.requestAnimationFrame(() => focusElementHit(elementId));
        });
      };
      frame = window.requestAnimationFrame(attempt);
    });
    return () => {
      window.cancelAnimationFrame(frame);
      unsubscribe();
      // Like a waiting command, a waiting request survives a remount.
      if (waiting) requestCanvasFocus(waiting);
    };
  }, [padding, setViewport, storeApi]);
}

/**
 * Runs the view commands Quick actions sends. A canvas that is still mounting
 * first finishes sizing and its own initial fit, which would undo the command.
 */
export function useCanvasCommands(run: (command: CanvasCommand) => void) {
  const storeApi = useStoreApi();
  useEffect(() => {
    let frame = 0;
    let waiting: CanvasCommand | null = null;
    const unsubscribe = subscribeCanvasCommand((command) => {
      window.cancelAnimationFrame(frame);
      waiting = command;
      let waited = 0;
      const attempt = () => {
        const { width, height, panZoom, fitViewQueued } = storeApi.getState();
        const ready = width > 0 && height > 0 && panZoom && !fitViewQueued;
        if (!ready && waited < FOCUS_WAIT_FRAMES) {
          waited += 1;
          frame = window.requestAnimationFrame(attempt);
          return;
        }
        waiting = null;
        run(command);
      };
      attempt();
    });
    return () => {
      window.cancelAnimationFrame(frame);
      unsubscribe();
      // A command still waiting goes back in line for the next subscriber,
      // such as the remount strict mode performs.
      if (waiting) requestCanvasCommand(waiting);
    };
  }, [run, storeApi]);
}

/**
 * Focus mode shows or hides the side panels, which resizes the pane; shifting
 * the viewport by half the width change keeps the view centred where it was.
 */
export function useFocusModeRecenter(focusMode: boolean) {
  const storeApi = useStoreApi();
  const { setViewport } = useReactFlow();
  const previous = useRef(focusMode);
  const settling = useRef<{ widthBefore: number; frame: number } | null>(null);

  useLayoutEffect(() => {
    if (previous.current === focusMode) return;
    previous.current = focusMode;
    // React Flow's resize observer has not seen this commit yet, so its width
    // is the pre-toggle one; a toggle back before the shift lands keeps the
    // width the pending shift started from.
    const pending = settling.current;
    if (pending) window.cancelAnimationFrame(pending.frame);
    const settle = {
      widthBefore: pending?.widthBefore ?? storeApi.getState().width,
      frame: 0,
    };
    settling.current = settle;
    settle.frame = window.requestAnimationFrame(() => {
      settle.frame = window.requestAnimationFrame(() => {
        settling.current = null;
        const { domNode, transform } = storeApi.getState();
        const [x, y, zoom] = transform;
        const delta = (domNode?.offsetWidth ?? settle.widthBefore) - settle.widthBefore;
        if (settle.widthBefore > 0 && delta !== 0) void setViewport({ x: x + delta / 2, y, zoom });
      });
    });
  }, [focusMode, setViewport, storeApi]);

  useEffect(
    () => () => {
      if (settling.current) window.cancelAnimationFrame(settling.current.frame);
    },
    [],
  );
}

export function ZoomControls({ empty, onFitAll }: { empty: boolean; onFitAll(): void }) {
  const { zoomIn, zoomOut, zoomTo } = useReactFlow();
  const zoom = useStore((state) => state.transform[2]);
  const minZoom = useStore((state) => state.minZoom);
  const maxZoom = useStore((state) => state.maxZoom);
  const percent = formatZoomPercent(zoom);

  return (
    <Controls
      className="canvas-zoom"
      orientation="horizontal"
      showZoom={false}
      showFitView={false}
      showInteractive={false}
      aria-label="Canvas zoom"
    >
      <ControlButton
        onClick={() => void zoomOut({ duration: 160 })}
        disabled={zoom <= minZoom + 1e-6}
        {...tooltipProps('Zoom out', 'minus')}
        aria-label="Zoom out"
      >
        <MinusIcon size={15} strokeWidth={1.75} />
      </ControlButton>
      <ControlButton
        className="canvas-zoom__level"
        onClick={() => void zoomTo(1, { duration: 250 })}
        {...tooltipProps('Zoom to 100%', 'shift+0')}
        aria-label={`Zoom level ${percent}. Reset to 100%`}
      >
        {percent}
      </ControlButton>
      <ControlButton
        onClick={() => void zoomIn({ duration: 160 })}
        disabled={zoom >= maxZoom - 1e-6}
        {...tooltipProps('Zoom in', 'plus')}
        aria-label="Zoom in"
      >
        <PlusIcon size={15} strokeWidth={1.75} />
      </ControlButton>
      <span className="canvas-zoom__divider" aria-hidden="true" />
      <ControlButton
        onClick={onFitAll}
        disabled={empty}
        {...(empty
          ? tooltipProps('No designs on the canvas yet')
          : tooltipProps('Fit all designs', 'shift+1'))}
        aria-label="Fit all designs"
      >
        <MaximizeIcon size={15} strokeWidth={1.75} />
      </ControlButton>
    </Controls>
  );
}

function EmptyCanvasArt() {
  return (
    <svg
      className="canvas-empty__art"
      width="152"
      height="96"
      viewBox="0 0 152 96"
      aria-hidden="true"
    >
      <g transform="rotate(-9 40 52)">
        <rect className="canvas-empty__sheet" x="10" y="26" width="58" height="46" rx="4" />
        <rect className="canvas-empty__ink-soft" x="18" y="36" width="30" height="4" rx="2" />
        <rect className="canvas-empty__ink-soft" x="18" y="46" width="20" height="10" rx="2" />
      </g>
      <g transform="rotate(8 116 46)">
        <rect className="canvas-empty__sheet" x="92" y="14" width="44" height="64" rx="4" />
        <circle className="canvas-empty__hole" cx="114" cy="24" r="3" />
        <rect className="canvas-empty__ink-soft" x="100" y="36" width="28" height="4" rx="2" />
        <rect className="canvas-empty__accent-soft" x="100" y="48" width="22" height="12" rx="2" />
      </g>
      <rect
        className="canvas-empty__sheet canvas-empty__sheet--front"
        x="42"
        y="12"
        width="68"
        height="72"
        rx="5"
      />
      <path className="canvas-empty__accent" d="M42 17a5 5 0 0 1 5-5h58a5 5 0 0 1 5 5v11H42z" />
      <rect className="canvas-empty__ink-soft" x="50" y="38" width="40" height="4" rx="2" />
      <rect className="canvas-empty__ink" x="50" y="50" width="30" height="14" rx="2" />
      <rect className="canvas-empty__ink-soft" x="84" y="54" width="16" height="6" rx="2" />
      <rect className="canvas-empty__ink-soft" x="50" y="72" width="52" height="3" rx="1.5" />
    </svg>
  );
}

export function EmptyCanvas({
  onPickTemplate,
  onStartBlank,
}: {
  onPickTemplate(): void;
  onStartBlank(sizeId: string): void;
}) {
  return (
    <div className="canvas-empty">
      <section
        className="canvas-empty__card nodrag nopan nowheel"
        aria-labelledby="canvas-empty-title"
      >
        <EmptyCanvasArt />
        <h2 id="canvas-empty-title" className="canvas-empty__title">
          Start your first design
        </h2>
        <p className="canvas-empty__body">
          Pick a ready-made price tag, shelf label or poster, then bind it to your products. Or
          begin blank and build it element by element.
        </p>
        <button
          tabIndex={0}
          type="button"
          className="button button--primary canvas-empty__primary"
          onClick={onPickTemplate}
        >
          <LayoutTemplateIcon size={16} strokeWidth={1.75} aria-hidden="true" />
          Pick a template
        </button>
        <div className="canvas-empty__divider" role="presentation">
          <span>or start blank</span>
        </div>
        <div className="canvas-empty__presets" role="group" aria-label="Start blank">
          {BLANK_DESIGN_PRESETS.map((preset) => {
            const size = blankPresetSize(preset.sizeId);
            const landscape = size.widthMm >= size.heightMm;
            const glyph = landscape
              ? { width: 30, height: (30 * size.heightMm) / size.widthMm }
              : { width: (30 * size.widthMm) / size.heightMm, height: 30 };
            return (
              <button
                tabIndex={0}
                key={preset.sizeId}
                type="button"
                className="canvas-empty__preset"
                onClick={() => onStartBlank(preset.sizeId)}
                aria-label={`Start blank ${preset.label}, ${formatMm(size.widthMm)} by ${formatMm(size.heightMm)} millimetres`}
              >
                <span className="canvas-empty__glyph-frame" aria-hidden="true">
                  <span className="canvas-empty__glyph" style={glyph} />
                </span>
                <span className="canvas-empty__preset-name">{preset.label}</span>
                <span className="canvas-empty__preset-size">
                  {formatMm(size.widthMm)}×{formatMm(size.heightMm)} mm
                </span>
              </button>
            );
          })}
        </div>
        <p className="canvas-empty__tip">
          <kbd>{formatShortcut('mod+k', PLATFORM)}</kbd> to search every command
          <span aria-hidden="true"> · </span>
          <kbd>?</kbd> for shortcuts
        </p>
      </section>
    </div>
  );
}
