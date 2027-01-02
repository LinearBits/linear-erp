import { MiniMap, Panel, useReactFlow, type Node } from '@xyflow/react';
import {
  CheckCircle2Icon,
  KeyboardIcon,
  ListTreeIcon,
  LockIcon,
  MagnetIcon,
  MapIcon,
  Minimize2Icon,
  NetworkIcon,
  PanelLeftCloseIcon,
  PanelLeftOpenIcon,
  PlusIcon,
  Settings2Icon,
  TriangleAlertIcon,
  UnlockIcon,
} from 'lucide-react';
import { Btn, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { WorkflowNodeKind } from '../lib/types';

const MINIMAP_STYLE = { width: 152, height: 96 } as const;

const MINIMAP_FILL: Readonly<Record<WorkflowNodeKind, string>> = {
  trigger: 'var(--accent)',
  condition: 'var(--warn)',
  branch: 'var(--warn)',
  action: 'var(--good)',
  output: 'var(--border-strong)',
  delay: 'var(--border-strong)',
  script: 'var(--border-strong)',
  logic: 'var(--border-strong)',
  note: 'var(--warn-bg)',
};

const minimapColor = (node: Node) =>
  MINIMAP_FILL[node.type as WorkflowNodeKind] ?? 'var(--border-strong)';

/** Compact floating canvas controls: outline, live lint badge, layout direction, snap/lock/zoom bar, minimap. */
export function CanvasPanels({
  editable,
  showPalette,
  paletteShown,
  minimapShown,
  workflowSettingsOpen,
  snapToGrid,
  locked,
  compactCards,
  layoutDir,
  lintCount,
  onAddStep,
  onQuickAdd,
  onOutline,
  onLint,
  onWorkflowSettings,
  onTogglePalette,
  onToggleMinimap,
  onToggleSnap,
  onToggleLock,
  onToggleCompact,
  onToggleDirection,
  onTidy,
  onShortcuts,
}: {
  readonly editable: boolean;
  readonly showPalette: boolean;
  readonly paletteShown: boolean;
  readonly minimapShown: boolean;
  readonly workflowSettingsOpen: boolean;
  readonly snapToGrid: boolean;
  readonly locked: boolean;
  readonly compactCards: boolean;
  readonly layoutDir: 'LR' | 'TB';
  readonly lintCount: number;
  readonly onAddStep: () => void;
  readonly onQuickAdd: () => void;
  readonly onOutline: () => void;
  readonly onLint: () => void;
  readonly onWorkflowSettings: () => void;
  readonly onTogglePalette: () => void;
  readonly onToggleMinimap: () => void;
  readonly onToggleSnap: () => void;
  readonly onToggleLock: () => void;
  readonly onToggleCompact: () => void;
  readonly onToggleDirection: () => void;
  readonly onTidy: () => void;
  readonly onShortcuts: () => void;
}) {
  const flow = useReactFlow();
  return (
    <>
      {minimapShown && (
        <MiniMap
          pannable
          zoomable
          position="bottom-right"
          ariaLabel="Workflow overview"
          nodeColor={minimapColor}
          nodeStrokeWidth={2}
          nodeBorderRadius={4}
          maskColor="color-mix(in srgb, var(--bg) 62%, transparent)"
          bgColor="var(--surface)"
          className={cn(
            RADIUS_CTRL,
            '!m-2 hidden overflow-hidden border border-edge shadow-[var(--shadow-md)] lg:block',
          )}
          style={MINIMAP_STYLE}
        />
      )}
      <Panel position="top-left" className="flex gap-1">
        {editable && (
          <Btn
            variant="primary"
            className={cn(showPalette && 'md:hidden')}
            icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
            onClick={onAddStep}
          >
            Add step
          </Btn>
        )}
        <Btn
          variant="ghost"
          size="xs"
          className="md:hidden"
          icon={<Settings2Icon aria-hidden="true" className="size-3.5" />}
          aria-expanded={workflowSettingsOpen}
          onClick={onWorkflowSettings}
        >
          Workflow
        </Btn>
      </Panel>
      <Panel
        position="top-right"
        className="flex flex-wrap items-center gap-1 rounded-[var(--radius)] border border-edge bg-panel/90 p-1 shadow-[var(--shadow-sm)] backdrop-blur-xs"
      >
        {editable && (
          <Btn
            variant="quiet"
            size="xs"
            aria-label="Quick add step"
            title="Quick add step (a)"
            icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
            onClick={onQuickAdd}
          />
        )}
        <Btn
          variant="quiet"
          size="xs"
          aria-label="Step outline"
          title="Step outline"
          icon={<ListTreeIcon aria-hidden="true" className="size-3.5" />}
          onClick={onOutline}
        />
        <Btn
          variant="quiet"
          size="xs"
          aria-label="Canvas health checks"
          title="Live canvas checks"
          className={lintCount > 0 ? 'text-warn' : 'text-good'}
          icon={
            lintCount > 0 ? (
              <TriangleAlertIcon aria-hidden="true" className="size-3.5" />
            ) : (
              <CheckCircle2Icon aria-hidden="true" className="size-3.5" />
            )
          }
          onClick={onLint}
        >
          {lintCount}
        </Btn>
        <Btn
          variant="quiet"
          size="xs"
          aria-pressed={compactCards}
          aria-label="Toggle compact cards"
          title={compactCards ? 'Show step summaries' : 'Compact step cards'}
          icon={<Minimize2Icon aria-hidden="true" className="size-3.5" />}
          onClick={onToggleCompact}
        />
        {editable && (
          <Btn
            variant="quiet"
            size="xs"
            className="max-md:hidden"
            aria-pressed={paletteShown}
            aria-label="Show step palette"
            title={paletteShown ? 'Hide step palette' : 'Show step palette'}
            icon={
              paletteShown ? (
                <PanelLeftCloseIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
              ) : (
                <PanelLeftOpenIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
              )
            }
            onClick={onTogglePalette}
          />
        )}
        <Btn
          variant="quiet"
          size="xs"
          className="max-lg:hidden"
          aria-pressed={minimapShown}
          aria-label="Show overview map"
          title={minimapShown ? 'Hide overview map' : 'Show overview map'}
          icon={<MapIcon aria-hidden="true" className="size-3.5" />}
          onClick={onToggleMinimap}
        />
        {editable && (
          <>
            <Btn
              variant="quiet"
              size="xs"
              title={`Switch layout to ${layoutDir === 'LR' ? 'vertical' : 'horizontal'}`}
              onClick={onToggleDirection}
            >
              {layoutDir}
            </Btn>
            <Btn
              variant="ghost"
              size="xs"
              icon={<NetworkIcon aria-hidden="true" className="size-3.5" />}
              onClick={onTidy}
            >
              Tidy up
            </Btn>
          </>
        )}
        <Btn
          variant="quiet"
          size="xs"
          aria-label="Keyboard shortcuts"
          aria-keyshortcuts="?"
          title="Keyboard shortcuts (?)"
          icon={<KeyboardIcon aria-hidden="true" className="size-3.5" />}
          onClick={onShortcuts}
        />
      </Panel>
      <Panel
        position="bottom-left"
        className="!ms-12 hidden items-center gap-0.5 rounded-full border border-edge bg-panel/90 px-1.5 py-0.5 shadow-[var(--shadow-sm)] backdrop-blur-xs sm:flex"
      >
        <Btn size="xs" variant="quiet" onClick={() => void flow.zoomTo(0.5)}>
          50%
        </Btn>
        <Btn size="xs" variant="quiet" onClick={() => void flow.zoomTo(1)}>
          100%
        </Btn>
        <Btn size="xs" variant="quiet" onClick={() => void flow.zoomTo(1.5)}>
          150%
        </Btn>
        <Btn
          size="xs"
          variant="quiet"
          onClick={() => void flow.fitView({ padding: 0.2, maxZoom: 1 })}
        >
          Fit
        </Btn>
        <span className="mx-1 h-3.5 w-px bg-edge" aria-hidden="true" />
        <Btn
          size="xs"
          variant={snapToGrid ? 'primary' : 'quiet'}
          aria-pressed={snapToGrid}
          aria-label="Snap to grid"
          title="Snap to grid"
          icon={<MagnetIcon className="size-3" aria-hidden="true" />}
          onClick={onToggleSnap}
        />
        <Btn
          size="xs"
          variant={locked ? 'primary' : 'quiet'}
          aria-pressed={locked}
          aria-label={locked ? 'Unlock canvas' : 'Lock canvas'}
          title={locked ? 'Unlock canvas' : 'Lock canvas'}
          icon={
            locked ? (
              <LockIcon className="size-3" aria-hidden="true" />
            ) : (
              <UnlockIcon className="size-3" aria-hidden="true" />
            )
          }
          onClick={onToggleLock}
        />
      </Panel>
    </>
  );
}
