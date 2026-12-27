import { lazy, Suspense, useEffect } from 'react';
import { LayoutTemplateIcon, MousePointerClickIcon, SquareStackIcon } from 'lucide-react';
import type { LabelNodeShape } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { detectShortcutPlatform, formatShortcut } from '../editor/editorChrome';
import { LabelInspector } from './LabelInspector';
import { LayersPanel } from './LayersPanel';
import { ProjectInspector } from './ProjectInspector';
import './inspector.css';
import type { JSX } from 'react';

const PLATFORM = detectShortcutPlatform();

const loadElementInspector = () => import('./ElementInspector');
const ElementInspector = lazy(() =>
  loadElementInspector().then((module) => ({ default: module.ElementInspector })),
);

function NothingSelected({
  hasDesigns,
  selectedCount,
}: {
  hasDesigns: boolean;
  /** Designs selected together; the panel edits one at a time. */
  selectedCount: number;
}) {
  const several = selectedCount > 1;
  const Icon = several ? SquareStackIcon : hasDesigns ? MousePointerClickIcon : LayoutTemplateIcon;
  return (
    <div className="inspector-hint" role="note">
      <span className="inspector-hint__icon" aria-hidden="true">
        <Icon size={15} />
      </span>
      <div>
        <p className="inspector-hint__title">
          {several
            ? `${selectedCount} designs selected`
            : hasDesigns
              ? 'Nothing selected'
              : 'Your canvas is empty'}
        </p>
        <p className="inspector-hint__body">
          {several ? (
            <>
              Drag to move them together, press <kbd>{formatShortcut('mod+d', PLATFORM)}</kbd> to
              duplicate or <kbd>{formatShortcut('delete', PLATFORM)}</kbd> to delete them. Select
              one design to edit its size, background and product.
            </>
          ) : hasDesigns ? (
            <>
              Select a design to edit its size, background and product. Double-click it — or press{' '}
              <kbd>Enter</kbd> — to edit its text, prices and images.
            </>
          ) : (
            <>Add a design from Templates or the Create panel. Its properties will appear here.</>
          )}
        </p>
      </div>
    </div>
  );
}

function countSelected(nodes: readonly LabelNodeShape[]): number {
  let count = 0;
  for (const node of nodes) if (node.selected) count += 1;
  return count;
}

export function InspectorPanel(): JSX.Element {
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const selectionKey = useProjectStore((state) => state.selectedElementIds.join('|'));
  const hasDesigns = useProjectStore((state) => state.nodes.length > 0);
  const selectedCount = useProjectStore((state) => countSelected(state.nodes));
  const selectedNodeId = useProjectStore((state) => {
    let found: string | null = null;
    let count = 0;
    for (const node of state.nodes) {
      if (node.selected) {
        count += 1;
        found = node.id;
      }
    }
    return count === 1 ? found : null;
  });

  // Fetched when a design opens for editing, so it is there for the first element picked.
  const editing = editingLabelId !== null;
  useEffect(() => {
    if (editing) loadElementInspector().catch(() => undefined);
  }, [editing]);

  if (editingLabelId)
    return (
      <>
        <LayersPanel key={`layers:${editingLabelId}`} nodeId={editingLabelId} />
        {selectionKey !== '' ? (
          <Suspense fallback={<p role="status">Loading properties…</p>}>
            <ElementInspector key={`${editingLabelId}:${selectionKey}`} nodeId={editingLabelId} />
          </Suspense>
        ) : (
          <LabelInspector key={editingLabelId} nodeId={editingLabelId} />
        )}
      </>
    );
  if (selectedNodeId) return <LabelInspector key={selectedNodeId} nodeId={selectedNodeId} />;
  return (
    <>
      <NothingSelected hasDesigns={hasDesigns} selectedCount={selectedCount} />
      <ProjectInspector />
    </>
  );
}
