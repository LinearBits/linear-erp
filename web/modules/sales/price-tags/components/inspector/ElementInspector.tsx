import { useRef } from 'react';
import {
  AlignCenterHorizontal,
  AlignCenterVertical,
  AlignEndHorizontal,
  AlignEndVertical,
  AlignHorizontalDistributeCenter,
  AlignStartHorizontal,
  AlignStartVertical,
  AlignVerticalDistributeCenter,
  Blend,
  ChevronDown,
  ChevronUp,
  ChevronsDown,
  ChevronsUp,
  Copy,
  Eye,
  EyeOff,
  Layers,
  Link2,
  Link2Off,
  Lock,
  LockOpen,
  RotateCw,
  SquareDashed,
  SquareDashedMousePointer,
  Trash2,
} from 'lucide-react';
import type { JSX } from 'react';
import type { Frame, LabelElement, LabelNodeShape, Product } from '../../types';
import { useProjectStore } from '../../store/projectStore';
import {
  bulkSectionNote,
  bulkTargets,
  mixedKeys,
  sharedOpacity,
  sharedShapePaint,
  sharedTextStyle,
  sharedValues,
  type BulkStylePatch,
  type SharedShapePaint,
} from '../../lib/bulkStyle';
import { alignFrames, isAspectLocked } from '../../lib/snapping';
import { roundMm } from '../../lib/units';
import { isRuleHidden } from '../../lib/visibility';
import { ShowWhenBadge, ShowWhenSection } from './ShowWhenSection';
import {
  ColorField,
  IconButton,
  InspectorEmpty,
  InspectorHeader,
  InspectorSection,
  NumberField,
  ReadOnlySections,
  ToggleRow,
} from './controls';
import {
  ELEMENT_TYPE_LABELS,
  MIN_FIELD_SIZE_MM,
  controlKey,
  distributeFrames,
  elementDisplayName,
  elementFallbackName,
  formatDimensions,
  formatFieldValue,
  lockedDeleteTitle,
  movableFrameUpdates,
  positionLimits,
  selectionCanMove,
  sizeFieldPatch,
  summarizeSelection,
  toggledAspectLock,
  typedPosition,
} from './inspectorMath';
import {
  ELEMENT_ICONS,
  GradientFields,
  SHAPE_ICONS,
  percent,
  priceFieldNote,
} from './ElementInspectorShared';
import { PriceSections, TextSections, TypographySection } from './ElementInspectorTextSections';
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
      <InspectorEmpty icon={<SquareDashed size={18} />} title="This design no longer exists">
        It may have been deleted or undone. Pick another design on the canvas.
      </InspectorEmpty>
    );

  const selected = node.data.elements.filter((element) => selectedIds.includes(element.id));
  if (selected.length === 0) {
    return (
      <InspectorEmpty
        icon={<SquareDashedMousePointer size={18} />}
        title="Element removed"
        action={
          <button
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

type StackDirection = 'up' | 'down' | 'front' | 'back';

function ArrangeToolbar({
  onStep,
  onReorder,
  canMove = () => true,
  onDuplicate,
  onDelete,
  deleteBlocked = null,
}: {
  onStep?: ((to: 'up' | 'down') => void) | undefined;
  onReorder(to: 'front' | 'back'): void;
  canMove?: ((to: StackDirection) => boolean) | undefined;
  onDuplicate(): void;
  onDelete(): void;
  /** Why Delete is unavailable, shown instead of its usual tooltip. */
  deleteBlocked?: string | null | undefined;
}): JSX.Element {
  return (
    <div className="inspector-toolbar">
      <div className="icon-group" role="group" aria-label="Arrange">
        {onStep && (
          <>
            <IconButton
              title="Bring forward"
              shortcut="alt+up"
              disabled={!canMove('up')}
              onClick={() => onStep('up')}
            >
              <ChevronUp size={15} />
            </IconButton>
            <IconButton
              title="Send backward"
              shortcut="alt+down"
              disabled={!canMove('down')}
              onClick={() => onStep('down')}
            >
              <ChevronDown size={15} />
            </IconButton>
          </>
        )}
        <IconButton
          title="Bring to front"
          shortcut="mod+]"
          disabled={!canMove('front')}
          onClick={() => onReorder('front')}
        >
          <ChevronsUp size={15} />
        </IconButton>
        <IconButton
          title="Send to back"
          shortcut="mod+["
          disabled={!canMove('back')}
          onClick={() => onReorder('back')}
        >
          <ChevronsDown size={15} />
        </IconButton>
      </div>
      <span className="inspector-toolbar__spacer" />
      <div className="icon-group" role="group" aria-label="Edit">
        <IconButton title="Duplicate" shortcut="mod+d" onClick={onDuplicate}>
          <Copy size={15} />
        </IconButton>
        <IconButton
          title={deleteBlocked ?? 'Delete'}
          shortcut={deleteBlocked ? undefined : 'delete'}
          disabled={deleteBlocked !== null}
          danger
          onClick={onDelete}
        >
          <Trash2 size={15} />
        </IconButton>
      </div>
    </div>
  );
}

function MultiInspector({
  node,
  elements,
  product,
}: {
  node: LabelNodeShape;
  elements: LabelElement[];
  product: Product | null;
}): JSX.Element {
  const setShowWhen = useProjectStore((state) => state.setElementsShowWhen);
  const settings = useProjectStore((state) => state.settings);
  const commit = useProjectStore((state) => state.commit);
  const applyFrames = useProjectStore((state) => state.applyFrames);
  const updateElementsStyle = useProjectStore((state) => state.updateElementsStyle);
  const reorderElements = useProjectStore((state) => state.reorderElements);
  const stepElements = useProjectStore((state) => state.stepElements);
  const toggleLocked = useProjectStore((state) => state.toggleElementsLocked);
  const toggleHidden = useProjectStore((state) => state.toggleElementsHidden);
  const duplicateElements = useProjectStore((state) => state.duplicateElements);
  const removeElements = useProjectStore((state) => state.removeElements);

  const { widthMm, heightMm } = node.data.size;
  const ids = elements.map((element) => element.id);
  const entries = elements.map((element) => ({
    id: element.id,
    frame: element.frame,
  }));
  const unlocked = entries.filter((_, index) => !elements[index]!.locked);
  const allLocked = elements.every((element) => element.locked === true);
  const allHidden = elements.every((element) => element.hidden === true);
  const targets = bulkTargets(elements);
  const opacity = sharedOpacity(targets.all) ?? {
    value: elements[0]!.opacity ?? 1,
    mixed: false,
  };
  const textStyle = sharedTextStyle(targets.text);
  const paint = sharedShapePaint(targets.shapes);
  const restyle = (patch: BulkStylePatch) => updateElementsStyle(node.id, ids, patch);
  const noteFor = (
    applies: number,
    locked: number,
    nouns: readonly [string, string],
    action?: string,
  ) => bulkSectionNote({ applies, locked, selected: elements.length }, nouns, action);
  const layerNote = noteFor(targets.all.length, targets.locked.all, ['element', 'elements']);
  const ruleNote = noteFor(
    targets.all.length,
    targets.locked.all,
    ['element', 'elements'],
    'change the rule',
  );
  const textNote = noteFor(targets.text.length, targets.locked.text, [
    'text element',
    'text elements',
  ]);
  const shapeNote = noteFor(targets.shapes.length, targets.locked.shapes, ['shape', 'shapes']);

  const place = (placed: Array<{ id: string; frame: Frame }> | null) => {
    const updates = movableFrameUpdates(elements, placed ?? []);
    if (updates.length === 0) return;
    commit();
    applyFrames(node.id, updates);
  };

  const align = (mode: 'left' | 'centerX' | 'right' | 'top' | 'centerY' | 'bottom') =>
    place(alignFrames(entries, mode, widthMm, heightMm));

  const distribute = (axis: 'x' | 'y') => place(distributeFrames(unlocked, axis));

  const canAlign = unlocked.length > 0;
  const canDistribute = unlocked.length >= 3;

  return (
    <div className="inspector">
      <InspectorHeader
        icon={<Layers size={16} />}
        name={`${elements.length} elements`}
        placeholder=""
        nameLabel=""
        meta={[
          targets.locked.all > 0 ? `${targets.locked.all} locked` : null,
          summarizeSelection(elements),
        ]
          .filter(Boolean)
          .join(' · ')}
        actions={
          <>
            <IconButton
              ghost
              title="Lock all"
              tooltip={allLocked ? 'Unlock all' : 'Lock all'}
              shortcut="mod+l"
              active={allLocked}
              onClick={() => toggleLocked(node.id, ids)}
            >
              {allLocked ? <Lock size={15} /> : <LockOpen size={15} />}
            </IconButton>
            <IconButton
              ghost
              title="Hide all"
              tooltip={allHidden ? 'Show all' : 'Hide all'}
              shortcut="mod+shift+h"
              active={allHidden}
              onClick={() => toggleHidden(node.id, ids)}
            >
              {allHidden ? <EyeOff size={15} /> : <Eye size={15} />}
            </IconButton>
          </>
        }
      />
      <InspectorSection id="align" title="Align & distribute">
        <div className="inspector-align-grid" role="group" aria-label="Align to the design">
          <IconButton title="Align left" disabled={!canAlign} onClick={() => align('left')}>
            <AlignStartVertical size={15} />
          </IconButton>
          <IconButton
            title="Align horizontal centres"
            disabled={!canAlign}
            onClick={() => align('centerX')}
          >
            <AlignCenterVertical size={15} />
          </IconButton>
          <IconButton title="Align right" disabled={!canAlign} onClick={() => align('right')}>
            <AlignEndVertical size={15} />
          </IconButton>
          <IconButton title="Align top" disabled={!canAlign} onClick={() => align('top')}>
            <AlignStartHorizontal size={15} />
          </IconButton>
          <IconButton
            title="Align vertical centres"
            disabled={!canAlign}
            onClick={() => align('centerY')}
          >
            <AlignCenterHorizontal size={15} />
          </IconButton>
          <IconButton title="Align bottom" disabled={!canAlign} onClick={() => align('bottom')}>
            <AlignEndHorizontal size={15} />
          </IconButton>
        </div>
        <div className="inspector-toolbar">
          <div className="icon-group" role="group" aria-label="Distribute">
            <IconButton
              title="Distribute horizontally"
              disabled={!canDistribute}
              onClick={() => distribute('x')}
            >
              <AlignHorizontalDistributeCenter size={15} />
            </IconButton>
            <IconButton
              title="Distribute vertically"
              disabled={!canDistribute}
              onClick={() => distribute('y')}
            >
              <AlignVerticalDistributeCenter size={15} />
            </IconButton>
          </div>
          <span className="inspector-row-label">
            {canDistribute
              ? 'Even spacing'
              : entries.length >= 3
                ? 'Unlock 3 or more to distribute'
                : 'Select 3 or more to distribute'}
          </span>
        </div>
      </InspectorSection>
      <InspectorSection
        id="layer"
        title="Layer"
        summary={opacity.mixed ? 'Mixed' : percent(opacity.value)}
      >
        <div className="inspector-grid">
          <NumberField
            inline
            label="Opacity"
            icon={<Blend size={13} />}
            ariaLabel="Opacity (%)"
            unit="%"
            mixed={opacity.mixed}
            disabled={targets.all.length === 0}
            value={Math.round(opacity.value * 100)}
            step={1}
            min={0}
            max={100}
            onCommit={(next) => restyle({ opacity: next / 100 })}
          />
        </div>
        {layerNote ? <p className="inspector__note">{layerNote}</p> : null}
        <ArrangeToolbar
          onStep={(to) => stepElements(node.id, ids, to)}
          onReorder={(to) => reorderElements(node.id, ids, to)}
          canMove={(to) => selectionCanMove(node.data.elements, ids, to)}
          onDuplicate={() => duplicateElements(node.id, ids)}
          onDelete={() => removeElements(node.id, ids)}
          deleteBlocked={allLocked ? lockedDeleteTitle(elements.length) : null}
        />
      </InspectorSection>
      <ShowWhenSection
        rules={elements.map((element) => element.showWhen)}
        product={product}
        offCount={elements.filter((element) => isRuleHidden(element, product, settings)).length}
        note={ruleNote}
        disabled={targets.all.length === 0}
        onChange={(rule) => setShowWhen(node.id, ids, rule)}
      />
      {textStyle ? (
        <TypographySection
          style={sharedValues(textStyle)}
          mixed={mixedKeys(textStyle)}
          note={textNote}
          onPatch={(text) => restyle({ text })}
        />
      ) : textNote ? (
        <InspectorSection id="typography" title="Typography" summary="Locked">
          <p className="inspector__note">{textNote}</p>
        </InspectorSection>
      ) : null}
      {paint ? (
        <MultiShapeSections
          paint={paint}
          note={shapeNote}
          onPatch={(shape) => restyle({ shape })}
        />
      ) : shapeNote ? (
        <InspectorSection id="fill" title="Fill" summary="Locked">
          <p className="inspector__note">{shapeNote}</p>
        </InspectorSection>
      ) : null}
    </div>
  );
}

function MultiShapeSections({
  paint,
  note,
  onPatch,
}: {
  paint: SharedShapePaint;
  note: string | null;
  onPatch(patch: NonNullable<BulkStylePatch['shape']>): void;
}): JSX.Element {
  const { fill, outline, strokeColor, strokeWidthMm } = paint;
  const strokeSummaryText = outline.mixed
    ? 'Mixed'
    : !outline.value
      ? 'None'
      : strokeWidthMm && !strokeWidthMm.mixed
        ? `${formatFieldValue(strokeWidthMm.value, 0.1, 'mm')} mm`
        : 'Mixed widths';

  return (
    <>
      <InspectorSection
        id="fill"
        title="Fill"
        summary={fill.mixed ? 'Mixed' : paint.gradients > 0 ? 'Gradient' : fill.value.toUpperCase()}
      >
        {note ? <p className="inspector__note">{note}</p> : null}
        <ColorField
          label="Colour"
          value={fill.value}
          mixed={fill.mixed}
          onChange={(next) => onPatch({ fill: next })}
        />
        {paint.gradients > 0 ? (
          <p className="inspector__note">
            {paint.gradients === 1
              ? 'One shape uses a gradient; picking a colour replaces it.'
              : `${paint.gradients} shapes use gradients; picking a colour replaces them.`}
          </p>
        ) : null}
      </InspectorSection>
      <InspectorSection id="stroke" title="Stroke" summary={strokeSummaryText}>
        <ToggleRow
          label="Outline"
          hint={outline.mixed ? 'Mixed: only some shapes have one' : undefined}
          checked={outline.value && !outline.mixed}
          onChange={(on) => onPatch({ outline: on })}
        />
        {strokeColor && strokeWidthMm ? (
          <div className="inspector__nested">
            <ColorField
              label="Stroke colour"
              value={strokeColor.value}
              mixed={strokeColor.mixed}
              onChange={(next) => onPatch({ strokeColor: next })}
            />
            <div className="inspector-grid">
              <NumberField
                label="Width"
                unit="mm"
                value={strokeWidthMm.value}
                mixed={strokeWidthMm.mixed}
                step={0.1}
                min={0.1}
                max={6}
                onCommit={(next) => onPatch({ strokeWidthMm: roundMm(next) })}
              />
            </div>
          </div>
        ) : null}
      </InspectorSection>
    </>
  );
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
              {locked ? <Lock size={15} /> : <LockOpen size={15} />}
            </IconButton>
            <IconButton
              ghost
              title="Hide"
              tooltip={hidden ? 'Show' : 'Hide'}
              shortcut="mod+shift+h"
              active={hidden}
              onClick={() => toggle('hide', { hidden: !hidden || undefined }, !hidden)}
            >
              {hidden ? <EyeOff size={15} /> : <Eye size={15} />}
            </IconButton>
          </>
        }
      />

      {locked ? (
        <div className="inspector-callout" role="note">
          <Lock size={14} aria-hidden="true" />
          <div className="inspector-callout__body">
            <p>Locked — unlock to move, edit or delete it.</p>
            <button
              type="button"
              className="button button--small"
              onClick={() => {
                // This callout goes with the lock; the lock toggle stays.
                lockToggle.current?.focus();
                toggle('lock', { locked: undefined }, false);
              }}
            >
              <LockOpen size={13} />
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
            {aspectLocked ? <Link2 size={14} /> : <Link2Off size={14} />}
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
            icon={<RotateCw size={13} />}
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
            icon={<Blend size={13} />}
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
