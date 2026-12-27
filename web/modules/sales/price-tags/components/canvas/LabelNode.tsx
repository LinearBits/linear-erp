import { memo, useMemo, useState } from 'react';
import type { NodeProps } from '@xyflow/react';
import {
  ImagePlusIcon,
  Link2OffIcon,
  PackageIcon,
  PenLineIcon,
  Trash2Icon,
  TriangleAlertIcon,
  Undo2Icon,
  XIcon,
} from 'lucide-react';
import type { LabelData } from '../../lib/types';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RegionFallback } from '../app/RegionBoundary';
import { stepOutOfEditing } from '../editor/useKeyboardShortcuts';
import { AD_BLOCK_MIME, isAdBlockKind } from '../../lib/adBlocks';
import { BADGE_MIME, parseBadgeDrag } from '../../lib/badges';
import { createElement } from '../../lib/elementFactory';
import { containsArabic, resolveTextDirection } from '../../lib/fonts';
import { importImageFile } from '../../lib/imageImport';
import { useFontsVersion } from '../../hooks/useFontsVersion';
import { resolveLabel } from '../../lib/labelRender';
import { MM_TO_PX } from '../../lib/units';
import { useProjectStore } from '../../store/projectStore';
import { designDisplayName, formatMm, warningSummary } from './canvasChrome';
import { insertAdBlock, insertBadge } from '../design/badgeInsert';
import { readBadgeLanguage } from '../design/designPanelModel';
import { ElementLayer } from './ElementLayer';
import { LabelCanvas } from '../label/LabelCanvas';
import type { JSX } from 'react';

type LabelNodeKeyEvent = Pick<React.KeyboardEvent, 'key' | 'preventDefault' | 'stopPropagation'> & {
  currentTarget: Pick<HTMLElement, 'focus'>;
};

export function handleLabelNodeKeyDown(event: LabelNodeKeyEvent, nodeId: string): void {
  const store = useProjectStore.getState();
  if (event.key === 'Enter' || event.key === 'F2') {
    event.preventDefault();
    event.stopPropagation();
    store.setEditingLabel(nodeId);
  } else if (event.key === 'Escape' && store.editingLabelId === nodeId) {
    event.preventDefault();
    event.stopPropagation();
    // The focused element hit unmounts when editing ends; keep focus on the
    // design so the next Escape or Enter still lands here.
    event.currentTarget.focus({ preventScroll: true });
    stepOutOfEditing();
  }
}

/** The node's own footprint, so a design that can't be drawn keeps its place. */
function brokenNodeSize(data: unknown): {
  width: number;
  height: number;
} {
  const size = (data as { size?: { widthMm?: unknown; heightMm?: unknown } | undefined })?.size;
  const mm = (value: unknown, fallback: number): number =>
    typeof value === 'number' && Number.isFinite(value) && value > 0
      ? Math.min(value, 1000)
      : fallback;
  return {
    width: mm(size?.widthMm, 60) * MM_TO_PX,
    height: mm(size?.heightMm, 40) * MM_TO_PX,
  };
}

/**
 * A design whose data the renderer can't cope with — from an import, a
 * half-applied edit or a bug — would otherwise blank the whole canvas. It
 * stays a rectangle the person can undo their way out of, or delete.
 */
function BrokenLabelNode({
  id,
  data,
  error,
  retry,
}: {
  id: string;
  data: unknown;
  error: Error;
  retry(): void;
}): JSX.Element {
  const { width, height } = brokenNodeSize(data);
  const canUndo = useProjectStore((state) => state.past.length > 0);
  return (
    <div className="label-node label-node--broken" style={{ width, height }}>
      <div className="label-node__broken">
        <RegionFallback name="design" error={error} retry={retry} compact>
          <button
            tabIndex={!canUndo ? -1 : 0}
            type="button"
            className="button button--small"
            disabled={!canUndo}
            title={canUndo ? 'Undo the last change' : 'There is nothing left to undo here'}
            onClick={() => useProjectStore.getState().undo()}
          >
            <Undo2Icon size={14} aria-hidden="true" />
            Undo
          </button>
          <button
            tabIndex={0}
            type="button"
            className="button button--small button--danger"
            title="Remove this design from the canvas"
            onClick={() => useProjectStore.getState().deleteNodes([id])}
          >
            <Trash2Icon size={14} aria-hidden="true" />
            Delete
          </button>
        </RegionFallback>
      </div>
    </div>
  );
}

function LabelNodeBody({ id, data, selected }: NodeProps) {
  const labelData = data as unknown as LabelData;
  const editing = useProjectStore((state) => state.editingLabelId === id);
  const setEditingLabel = useProjectStore((state) => state.setEditingLabel);
  const settings = useProjectStore((state) => state.settings);
  const [dropActive, setDropActive] = useState(false);
  const [dropError, setDropError] = useState<string | null>(null);
  const product = useProjectStore((state) =>
    labelData.productId ? (state.products[labelData.productId] ?? null) : null,
  );

  const fontsVersion = useFontsVersion();
  const resolved = useMemo(() => {
    void fontsVersion;
    return resolveLabel(labelData, product, {
      settings,
      preview: product === null,
      keepRuleHidden: editing,
    });
  }, [labelData, product, settings, editing, fontsVersion]);

  const widthPx = labelData.size.widthMm * MM_TO_PX;
  const heightPx = labelData.size.heightMm * MM_TO_PX;
  const displayName = designDisplayName(labelData, product);
  const displayNameDirection = resolveTextDirection(displayName);
  const productMissing = labelData.productId !== null && product === null;
  const warningCount = resolved.warnings.length;
  const dims = `${formatMm(labelData.size.widthMm)}×${formatMm(labelData.size.heightMm)} mm`;

  const accessibleName = [
    `${displayName} design, ${formatMm(labelData.size.widthMm)} by ${formatMm(labelData.size.heightMm)} millimeters`,
    product ? 'linked to a product' : null,
    productMissing ? 'its linked product was removed' : null,
    warningCount > 0 ? warningSummary(warningCount) : null,
  ]
    .filter(Boolean)
    .join(', ');

  const dropPoint = (event: React.DragEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect();
    return {
      xMm: ((event.clientX - rect.left) / Math.max(rect.width, 1)) * labelData.size.widthMm,
      yMm: ((event.clientY - rect.top) / Math.max(rect.height, 1)) * labelData.size.heightMm,
    };
  };

  const handleDrop = async (event: React.DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.stopPropagation();
    setDropActive(false);
    const at = dropPoint(event);
    const blockKind = event.dataTransfer.getData(AD_BLOCK_MIME);

    if (isAdBlockKind(blockKind)) {
      insertAdBlock(id, blockKind, readBadgeLanguage(), at);
      setDropError(null);
      return;
    }

    const productId = event.dataTransfer.getData('application/x-pricetag-product-id');
    if (productId) {
      useProjectStore.getState().bindProduct(id, productId);
      setDropError(null);
      return;
    }

    const badge = parseBadgeDrag(event.dataTransfer.getData(BADGE_MIME));
    if (badge) {
      insertBadge(id, badge.id, badge.language, at);
      setDropError(null);
      return;
    }

    const file = [...event.dataTransfer.files].find((entry) => entry.type.startsWith('image/'));
    if (!file) return;
    try {
      const imported = await importImageFile(file);
      const current = useProjectStore.getState().nodes.find((node) => node.id === id);
      if (!current) return;
      const placeholder = current.data.elements.find(
        (element) => element.type === 'image' && element.src === '',
      );
      useProjectStore.getState().setEditingLabel(id);
      if (placeholder?.type === 'image') {
        if (current.data.productId && useProjectStore.getState().products[current.data.productId]) {
          useProjectStore
            .getState()
            .updateProduct(current.data.productId, { imageSrc: imported.src });
        } else {
          useProjectStore.getState().updateElement(id, placeholder.id, { src: imported.src });
        }
        useProjectStore.getState().setSelectedElements([placeholder.id]);
      } else {
        const element = createElement('image', {
          labelWidthMm: labelData.size.widthMm,
          labelHeightMm: labelData.size.heightMm,
          at,
        });
        if (element.type === 'image') {
          element.src = imported.src;
          element.fit = 'cover';
          const ratio = imported.widthPx / imported.heightPx;
          const maxW = labelData.size.widthMm * 0.52;
          const maxH = labelData.size.heightMm * 0.45;
          const wMm = Math.min(maxW, maxH * ratio);
          const hMm = Math.min(maxH, maxW / ratio);
          element.frame = {
            xMm: Math.min(Math.max(0, at.xMm - wMm / 2), labelData.size.widthMm - wMm),
            yMm: Math.min(Math.max(0, at.yMm - hMm / 2), labelData.size.heightMm - hMm),
            wMm,
            hMm,
          };
        }
        useProjectStore.getState().addElement(id, element);
      }
      setDropError(null);
    } catch (error) {
      setDropError(error instanceof Error ? error.message : 'Could not import that image.');
    }
  };

  return (
    <div
      className={`label-node${selected ? ' is-selected' : ''}${editing ? ' is-editing nodrag nopan' : ''}${warningCount > 0 ? ' has-warnings' : ''}`}
      style={{ width: widthPx, height: heightPx }}
      role="button"
      tabIndex={0}
      aria-label={`${accessibleName}${editing ? ', editing' : '. Press Enter to edit'}`}
      onDragEnter={(event) => {
        event.preventDefault();
        setDropActive(true);
      }}
      onDragOver={(event) => {
        event.preventDefault();
        event.dataTransfer.dropEffect = 'copy';
        setDropActive(true);
      }}
      onDragLeave={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          setDropActive(false);
        }
      }}
      onDrop={(event) => void handleDrop(event)}
      onDoubleClick={(event) => {
        event.stopPropagation();
        setEditingLabel(id);
      }}
      onKeyDown={(event) => handleLabelNodeKeyDown(event, id)}
    >
      <div className="label-node__title" aria-hidden="true">
        {editing ? (
          <span className="label-node__editing" title="Press Esc to finish editing">
            <PenLineIcon size={10} strokeWidth={2.25} />
            Editing
          </span>
        ) : null}
        <span
          className="label-node__name"
          dir={displayNameDirection}
          lang={containsArabic(displayName) ? 'ar' : undefined}
          title={
            product && labelData.name !== displayName
              ? `${displayName} (${labelData.name})`
              : displayName
          }
        >
          {displayName}
        </span>
        <span className="label-node__dims">{dims}</span>
        <span className="label-node__meta">
          {product ? (
            <span
              className="label-node__badge"
              title={`Linked to ${product.name}${product.sku ? ` · SKU ${product.sku}` : ''}`}
            >
              <PackageIcon size={10} strokeWidth={2.25} />
              <span className="label-node__badge-text">{product.sku ? product.sku : 'Linked'}</span>
            </span>
          ) : null}
          {productMissing ? (
            <span
              className="label-node__badge label-node__badge--missing"
              title="The product linked to this design was removed. Bind another product in the inspector."
            >
              <Link2OffIcon size={10} strokeWidth={2.25} />
              <span className="label-node__badge-text">Missing product</span>
            </span>
          ) : null}
          {warningCount > 0 ? (
            <span
              className="label-node__warning"
              title={`${warningSummary(warningCount)}:\n${resolved.warnings.join('\n')}`}
            >
              <TriangleAlertIcon size={10} strokeWidth={2.25} />
              {warningCount}
            </span>
          ) : null}
        </span>
      </div>
      <LabelCanvas resolved={resolved} />
      {dropActive ? (
        <div className="label-node__drop-target">
          <div className="label-node__drop-card">
            <ImagePlusIcon size={18} strokeWidth={1.75} aria-hidden="true" />
            <strong>Drop to add</strong>
            <span>Photo, design block or badge</span>
          </div>
        </div>
      ) : null}
      {editing ? (
        <ElementLayer nodeId={id} data={labelData} ruleHiddenIds={resolved.ruleHiddenIds} />
      ) : null}
      {dropError ? (
        <button
          tabIndex={0}
          type="button"
          className="label-node__drop-error nodrag"
          role="alert"
          title="Dismiss"
          onClick={() => setDropError(null)}
          onKeyDown={(event) => {
            // Enter presses this button; the design's own Enter would start editing instead.
            if (event.key === 'Enter') event.stopPropagation();
          }}
        >
          <span>{dropError}</span>
          <XIcon size={12} strokeWidth={2} aria-hidden="true" />
        </button>
      ) : null}
    </div>
  );
}

export const LabelNode = memo(function LabelNode(props: NodeProps) {
  return (
    <PanelBoundary
      what="a design on the canvas"
      resetKeys={[props.data]}
      fallback={(retry, error) => (
        <BrokenLabelNode id={props.id} data={props.data} error={error} retry={retry} />
      )}
    >
      <LabelNodeBody {...props} />
    </PanelBoundary>
  );
});
