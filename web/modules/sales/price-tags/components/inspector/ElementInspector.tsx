import { useRef } from 'react';
import {
  BlendIcon,
  EyeIcon,
  EyeOffIcon,
  Link2Icon,
  Link2OffIcon,
  LockIcon,
  LockOpenIcon,
  RotateCwIcon,
  SquareDashedIcon,
  SquareDashedMousePointerIcon,
} from 'lucide-react';
import type { JSX } from 'react';
import type { Frame, LabelElement, LabelNodeShape, Product } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { isAspectLocked } from '../../lib/snapping';
import { isRuleHidden } from '../../lib/visibility';
import { ShowWhenBadge, ShowWhenSection } from './ShowWhenSection';
import {
  IconButton,
  InspectorEmpty,
  InspectorHeader,
  InspectorSection,
  NumberField,
  ReadOnlySections,
} from './controls';
import {
  ELEMENT_TYPE_LABELS,
  MIN_FIELD_SIZE_MM,
  controlKey,
  elementDisplayName,
  elementFallbackName,
  formatDimensions,
  lockedDeleteTitle,
  positionLimits,
  selectionCanMove,
  sizeFieldPatch,
  toggledAspectLock,
  typedPosition,
} from './inspectorMath';
import {
  ELEMENT_ICONS,
  GradientFields,
  SHAPE_ICONS,
  priceFieldNote,
} from './ElementInspectorShared';
import { ArrangeToolbar, MultiInspector } from './MultiInspector';
import { PriceSections, TextSections } from './ElementInspectorTextSections';
import {
  BarcodeSections,
  ImageSections,
  LineSections,
  QrSections,
  ShapeSections,
} from './ElementInspectorMediaSections';

export { ELEMENT_ICONS, SHAPE_ICONS, GradientFields, priceFieldNote };

interface ElementInspectorProps {
  nodeId: string;
}

export function ElementInspector({ nodeId }: ElementInspectorProps): JSX.Element {
  const node = useProjectStore((state) => state.nodes.find((entry) => entry.id === nodeId));
  const selectedIds = useProjectStore((state) => state.selectedElementIds);
  const setSelectedElements = useProjectStore((state) => state.setSelectedElements);
  const productId = node?.data.productId ?? null;
  const product = useProjectStore((state) =>
    productId ? (state.products[productId] ?? null) : null,
  );

  if (!node)
    return (
      <InspectorEmpty icon={<SquareDashedIcon size={18} />} title="This design no longer exists">
        It may have been deleted or undone. Pick another design on the canvas.
      </InspectorEmpty>
    );

  const selected = node.data.elements.filter((element) => selectedIds.includes(element.id));
  if (selected.length === 0) {
    return (
      <InspectorEmpty
        icon={<SquareDashedMousePointerIcon size={18} />}
        title="Element removed"
        action={
          <button
            tabIndex={0}
            type="button"
            className="button button--small"
            onClick={() => setSelectedElements([])}
          >
            Show design settings
          </button>
        }
      >
        The selected element is gone — it may have been deleted or undone.
      </InspectorEmpty>
    );
  }
  if (selected.length > 1)
    return <MultiInspector node={node} elements={selected} product={product} />;
  return <SingleInspector node={node} element={selected[0]!} product={product} />;
}

interface SingleInspectorProps {
  node: LabelNodeShape;
  element: LabelElement;
  product: Product | null;
}

function SingleInspector({ node, element, product }: SingleInspectorProps): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);
  const reorderElement = useProjectStore((state) => state.reorderElement);
  const stepElements = useProjectStore((state) => state.stepElements);
  const duplicateElements = useProjectStore((state) => state.duplicateElements);
  const removeElements = useProjectStore((state) => state.removeElements);
  const setShowWhen = useProjectStore((state) => state.setElementsShowWhen);
  const settings = useProjectStore((state) => state.settings);
  const lockToggle = useRef<HTMLButtonElement>(null);

  const patch = (value: Partial<LabelElement>, key?: string) =>
    updateElement(node.id, element.id, value, key ?? `el:${element.id}`);
  const patchFrame = (value: Partial<Frame>) =>
    patch({ frame: { ...element.frame, ...value } }, `frame:${element.id}`);
  const toggle = (control: string, value: Partial<LabelElement>, on: boolean) =>
    patch(value, controlKey(control, element.id, on));

  const Icon = element.type === 'shape' ? SHAPE_ICONS[element.shape] : ELEMENT_ICONS[element.type];
  const dims = formatDimensions(element.frame.wMm, element.frame.hMm);
  const status = [element.locked ? 'Locked' : null, element.hidden ? 'Hidden' : null].filter(
    Boolean,
  );
  const locked = element.locked ?? false;
  const hidden = element.hidden ?? false;
  const aspectLocked = isAspectLocked(element);
  const displayName = elementDisplayName(element);
  const ruleHidden = isRuleHidden(element, product, settings);
  // Status first, so a narrow panel clips the size rather than "Locked".
  const metaText = [...status, ELEMENT_TYPE_LABELS[element.type], dims].join(' · ');
  // Typed positions stop where a drag or nudge would.
  const limits = positionLimits(element.frame, node.data.size.widthMm, node.data.size.heightMm);

  return (
    <div className="inspector">
      <InspectorHeader
        icon={<Icon size={16} />}
        name={displayName}
        placeholder={elementFallbackName(element)}
        nameLabel="Element name"
        onRename={(next) => {
          if (next !== displayName) patch({ name: next || undefined }, `name:${element.id}`);
        }}
        meta={
          element.showWhen ? (
            <>
              <ShowWhenBadge rule={element.showWhen} off={ruleHidden} />
              {metaText}
            </>
          ) : (
            metaText
          )
        }
        metaTitle={metaText}
        actions={
          <>
            <IconButton
              ghost
              title="Lock"
              tooltip={locked ? 'Unlock' : 'Lock'}
              shortcut="mod+l"
              active={locked}
              buttonRef={lockToggle}
              onClick={() => toggle('lock', { locked: !locked || undefined }, !locked)}
            >
              {locked ? <LockIcon size={15} /> : <LockOpenIcon size={15} />}
            </IconButton>
            <IconButton
              ghost
              title="Hide"
              tooltip={hidden ? 'Show' : 'Hide'}
              shortcut="mod+shift+h"
              active={hidden}
              onClick={() => toggle('hide', { hidden: !hidden || undefined }, !hidden)}
            >
              {hidden ? <EyeOffIcon size={15} /> : <EyeIcon size={15} />}
            </IconButton>
          </>
        }
      />

      {locked ? (
        <div className="inspector-callout" role="note">
          <LockIcon size={14} aria-hidden="true" />
          <div className="inspector-callout__body">
            <p>Locked — unlock to move, edit or delete it.</p>
            <button
              tabIndex={0}
              type="button"
              className="button button--small"
              onClick={() => {
                // This callout goes with the lock; the lock toggle stays.
                lockToggle.current?.focus();
                toggle('lock', { locked: undefined }, false);
              }}
            >
              <LockOpenIcon size={13} />
              Unlock
            </button>
          </div>
        </div>
      ) : null}

      <InspectorSection id="layout" title="Layout" summary={dims}>
        <fieldset className="inspector-grid inspector-grid--frame" role="none" disabled={locked}>
          <NumberField
            inline
            label="X"
            unit="mm"
            ariaLabel="X position (mm)"
            value={element.frame.xMm}
            min={limits.x.min}
            max={limits.x.max}
            onCommit={(next) => patchFrame({ xMm: typedPosition(next, limits.x) })}
          />
          <span aria-hidden="true" />
          <NumberField
            inline
            label="Y"
            unit="mm"
            ariaLabel="Y position (mm)"
            value={element.frame.yMm}
            min={limits.y.min}
            max={limits.y.max}
            onCommit={(next) => patchFrame({ yMm: typedPosition(next, limits.y) })}
          />
          <NumberField
            inline
            label="W"
            unit="mm"
            ariaLabel="Width (mm)"
            value={element.frame.wMm}
            min={MIN_FIELD_SIZE_MM}
            onCommit={(next) =>
              patchFrame(sizeFieldPatch(element.frame, 'wMm', next, aspectLocked))
            }
          />
          <IconButton
            ghost
            title="Keep aspect ratio"
            active={aspectLocked}
            onClick={() =>
              toggle('aspect', { lockAspect: toggledAspectLock(element) }, !aspectLocked)
            }
          >
            {aspectLocked ? <Link2Icon size={14} /> : <Link2OffIcon size={14} />}
          </IconButton>
          <NumberField
            inline
            label="H"
            unit="mm"
            ariaLabel="Height (mm)"
            value={element.frame.hMm}
            min={MIN_FIELD_SIZE_MM}
            onCommit={(next) =>
              patchFrame(sizeFieldPatch(element.frame, 'hMm', next, aspectLocked))
            }
          />
          <NumberField
            inline
            label="Rotation"
            icon={<RotateCwIcon size={13} />}
            unit="°"
            ariaLabel="Rotation (degrees)"
            value={element.frame.rotationDeg ?? 0}
            step={1}
            min={-360}
            max={360}
            onCommit={(next) => patchFrame({ rotationDeg: next === 0 ? undefined : next })}
          />
          <span aria-hidden="true" />
          <NumberField
            inline
            label="Opacity"
            icon={<BlendIcon size={13} />}
            unit="%"
            ariaLabel="Opacity (%)"
            value={Math.round((element.opacity ?? 1) * 100)}
            step={1}
            min={0}
            max={100}
            onCommit={(next) => patch({ opacity: next / 100 }, `opacity:${element.id}`)}
          />
        </fieldset>
        <ArrangeToolbar
          onStep={(to) => stepElements(node.id, [element.id], to)}
          onReorder={(to) => reorderElement(node.id, element.id, to)}
          canMove={(to) => selectionCanMove(node.data.elements, [element.id], to)}
          onDuplicate={() => duplicateElements(node.id, [element.id])}
          onDelete={() => removeElements(node.id, [element.id])}
          deleteBlocked={locked ? lockedDeleteTitle(1) : null}
        />
      </InspectorSection>

      <ReadOnlySections value={locked}>
        <ShowWhenSection
          rules={[element.showWhen]}
          product={product}
          offCount={ruleHidden ? 1 : 0}
          onChange={(rule) => setShowWhen(node.id, [element.id], rule)}
        />

        {element.type === 'text' && (
          <TextSections nodeId={node.id} element={element} product={product} />
        )}
        {element.type === 'price' && (
          <PriceSections nodeId={node.id} element={element} product={product} />
        )}
        {element.type === 'barcode' && (
          <BarcodeSections nodeId={node.id} element={element} product={product} />
        )}
        {element.type === 'qrcode' && (
          <QrSections nodeId={node.id} element={element} product={product} />
        )}
        {element.type === 'image' && <ImageSections nodeId={node.id} element={element} />}
        {element.type === 'shape' && <ShapeSections nodeId={node.id} element={element} />}
        {element.type === 'line' && <LineSections nodeId={node.id} element={element} />}
      </ReadOnlySections>
    </div>
  );
}
