import type { JSX } from 'react';
import {
  AlignCenterHorizontalIcon,
  AlignCenterVerticalIcon,
  AlignEndHorizontalIcon,
  AlignEndVerticalIcon,
  AlignHorizontalDistributeCenterIcon,
  AlignStartHorizontalIcon,
  AlignStartVerticalIcon,
  AlignVerticalDistributeCenterIcon,
  BlendIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  ChevronsDownIcon,
  ChevronsUpIcon,
  CopyIcon,
  EyeIcon,
  EyeOffIcon,
  LayersIcon,
  LockIcon,
  LockOpenIcon,
  Trash2Icon,
} from 'lucide-react';
import type { Frame, LabelElement, LabelNodeShape, Product } from '../../lib/types';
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
import { alignFrames } from '../../lib/snapping';
import { roundMm } from '../../lib/units';
import { isRuleHidden } from '../../lib/visibility';
import { ShowWhenSection } from './ShowWhenSection';
import {
  ColorField,
  IconButton,
  InspectorHeader,
  InspectorSection,
  NumberField,
  ToggleRow,
} from './controls';
import {
  distributeFrames,
  formatFieldValue,
  lockedDeleteTitle,
  movableFrameUpdates,
  selectionCanMove,
  summarizeSelection,
} from './inspectorMath';
import { percent } from './ElementInspectorShared';
import { TypographySection } from './ElementInspectorTextSections';

type StackDirection = 'up' | 'down' | 'front' | 'back';

export function ArrangeToolbar({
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
              <ChevronUpIcon size={15} />
            </IconButton>
            <IconButton
              title="Send backward"
              shortcut="alt+down"
              disabled={!canMove('down')}
              onClick={() => onStep('down')}
            >
              <ChevronDownIcon size={15} />
            </IconButton>
          </>
        )}
        <IconButton
          title="Bring to front"
          shortcut="mod+]"
          disabled={!canMove('front')}
          onClick={() => onReorder('front')}
        >
          <ChevronsUpIcon size={15} />
        </IconButton>
        <IconButton
          title="Send to back"
          shortcut="mod+["
          disabled={!canMove('back')}
          onClick={() => onReorder('back')}
        >
          <ChevronsDownIcon size={15} />
        </IconButton>
      </div>
      <span className="inspector-toolbar__spacer" />
      <div className="icon-group" role="group" aria-label="Edit">
        <IconButton title="Duplicate" shortcut="mod+d" onClick={onDuplicate}>
          <CopyIcon size={15} />
        </IconButton>
        <IconButton
          title={deleteBlocked ?? 'Delete'}
          shortcut={deleteBlocked ? undefined : 'delete'}
          disabled={deleteBlocked !== null}
          danger
          onClick={onDelete}
        >
          <Trash2Icon size={15} />
        </IconButton>
      </div>
    </div>
  );
}

export function MultiInspector({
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
        icon={<LayersIcon size={16} />}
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
              {allLocked ? <LockIcon size={15} /> : <LockOpenIcon size={15} />}
            </IconButton>
            <IconButton
              ghost
              title="Hide all"
              tooltip={allHidden ? 'Show all' : 'Hide all'}
              shortcut="mod+shift+h"
              active={allHidden}
              onClick={() => toggleHidden(node.id, ids)}
            >
              {allHidden ? <EyeOffIcon size={15} /> : <EyeIcon size={15} />}
            </IconButton>
          </>
        }
      />
      <InspectorSection id="align" title="Align & distribute">
        <div className="inspector-align-grid" role="group" aria-label="Align to the design">
          <IconButton title="Align left" disabled={!canAlign} onClick={() => align('left')}>
            <AlignStartVerticalIcon size={15} />
          </IconButton>
          <IconButton
            title="Align horizontal centres"
            disabled={!canAlign}
            onClick={() => align('centerX')}
          >
            <AlignCenterVerticalIcon size={15} />
          </IconButton>
          <IconButton title="Align right" disabled={!canAlign} onClick={() => align('right')}>
            <AlignEndVerticalIcon size={15} />
          </IconButton>
          <IconButton title="Align top" disabled={!canAlign} onClick={() => align('top')}>
            <AlignStartHorizontalIcon size={15} />
          </IconButton>
          <IconButton
            title="Align vertical centres"
            disabled={!canAlign}
            onClick={() => align('centerY')}
          >
            <AlignCenterHorizontalIcon size={15} />
          </IconButton>
          <IconButton title="Align bottom" disabled={!canAlign} onClick={() => align('bottom')}>
            <AlignEndHorizontalIcon size={15} />
          </IconButton>
        </div>
        <div className="inspector-toolbar">
          <div className="icon-group" role="group" aria-label="Distribute">
            <IconButton
              title="Distribute horizontally"
              disabled={!canDistribute}
              onClick={() => distribute('x')}
            >
              <AlignHorizontalDistributeCenterIcon size={15} />
            </IconButton>
            <IconButton
              title="Distribute vertically"
              disabled={!canDistribute}
              onClick={() => distribute('y')}
            >
              <AlignVerticalDistributeCenterIcon size={15} />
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
            icon={<BlendIcon size={13} />}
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
