import { MiniMap, Panel, type Node } from '@xyflow/react';
import {
  KeyboardIcon,
  MapIcon as MapIcon,
  NetworkIcon,
  PanelLeftCloseIcon,
  PanelLeftOpenIcon,
  PlusIcon,
  Settings2Icon,
} from 'lucide-react';
import { Btn, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { WorkflowNodeKind } from '../lib/types';

const MINIMAP_STYLE = { width: 160, height: 104 } as const;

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

/**
 * What floats over the canvas (inside React Flow): the overview map, Add step
 * and the workflow settings on the left, the palette and map toggles, Tidy up
 * and the shortcuts on the right.
 */
export function CanvasPanels({
  editable,
  showPalette,
  paletteShown,
  minimapShown,
  workflowSettingsOpen,
  onAddStep,
  onWorkflowSettings,
  onTogglePalette,
  onToggleMinimap,
  onTidy,
  onShortcuts,
}: {
  readonly editable: boolean;
  /** The side palette is on screen (from `md`). */
  readonly showPalette: boolean;
  /** The viewer's palette choice, whether or not they may edit. */
  readonly paletteShown: boolean;
  readonly minimapShown: boolean;
  readonly workflowSettingsOpen: boolean;
  readonly onAddStep: () => void;
  readonly onWorkflowSettings: () => void;
  readonly onTogglePalette: () => void;
  readonly onToggleMinimap: () => void;
  readonly onTidy: () => void;
  readonly onShortcuts: () => void;
}) {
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
      <Panel position="top-right" className="flex gap-1">
        {editable && (
          <Btn
            variant="ghost"
            size="xs"
            className="max-md:hidden"
            aria-pressed={paletteShown}
            aria-label="Show step palette"
            title={paletteShown ? 'Hide the step palette' : 'Show the step palette'}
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
          variant="ghost"
          size="xs"
          className="max-lg:hidden"
          aria-pressed={minimapShown}
          aria-label="Show overview map"
          title={minimapShown ? 'Hide the overview map' : 'Show the overview map'}
          icon={<MapIcon aria-hidden="true" className="size-3.5" />}
          onClick={onToggleMinimap}
        />
        {editable && (
          <Btn
            variant="ghost"
            size="xs"
            icon={<NetworkIcon aria-hidden="true" className="size-3.5" />}
            onClick={onTidy}
          >
            Tidy up
          </Btn>
        )}
        <Btn
          variant="ghost"
          size="xs"
          aria-label="Keyboard shortcuts"
          aria-keyshortcuts="?"
          title="Keyboard shortcuts (?)"
          icon={<KeyboardIcon aria-hidden="true" className="size-3.5" />}
          onClick={onShortcuts}
        />
      </Panel>
    </>
  );
}
