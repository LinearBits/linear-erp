import { useEffect, useState } from 'react';
import {
  ArrowLeftRightIcon,
  ArrowRightIcon,
  ArrowLeftIcon,
  ArrowUpIcon,
  ArrowDownIcon,
  BarcodeIcon,
  BookmarkIcon,
  ChevronUpIcon,
  CircleIcon,
  CircleDollarSignIcon,
  CircleDotIcon,
  CloudIcon,
  ComponentIcon,
  DiamondIcon,
  GemIcon,
  HeartIcon,
  HexagonIcon,
  ImageIcon as ImageIcon,
  MessageCircleIcon,
  MessageSquareIcon,
  MinusIcon,
  MoveHorizontalIcon,
  OctagonIcon,
  PenToolIcon,
  PentagonIcon,
  PillIcon,
  PlusIcon,
  QrCodeIcon,
  ShapesIcon,
  SparklesIcon,
  SquareIcon,
  StarIcon,
  TriangleIcon,
  TypeIcon,
  type LucideIcon,
} from 'lucide-react';
import type { JSX } from 'react';
import type {
  DropShadow,
  ElementType,
  Gradient,
  Product,
  ProjectSettings,
  ShapeKind,
  Stroke,
  TextStroke,
  TextStyle,
} from '../../types';
import { useProjectStore, type ProjectState } from '../../store/projectStore';
import { SYMBOLOGY_OPTIONS } from '../../lib/barcode';
import type { Symbology } from '../../types';
import { cssGradient } from '../../lib/gradient';
import { formatVatRate } from '../../lib/pricing';
import { roundMm } from '../../lib/units';
import { ColorField, IconButton, NumberField, SliderRow, ToggleRow } from './controls';
import {
  colorOpacity,
  controlKey,
  defaultTextBox,
  formatFieldValue,
  withColorOpacity,
  type TextBox,
} from './inspectorMath';

export const ELEMENT_ICONS: Record<ElementType, LucideIcon> = {
  text: TypeIcon,
  price: CircleDollarSignIcon,
  barcode: BarcodeIcon,
  qrcode: QrCodeIcon,
  image: ImageIcon,
  shape: ShapesIcon,
  line: MinusIcon,
};

export const SHAPE_ICONS: Record<ShapeKind, LucideIcon> = {
  rect: SquareIcon,
  ellipse: CircleIcon,
  starburst: SparklesIcon,
  ribbon: BookmarkIcon,
  triangle: TriangleIcon,
  path: PenToolIcon,
  hexagon: HexagonIcon,
  octagon: OctagonIcon,
  pentagon: PentagonIcon,
  chevron: ChevronUpIcon,
  star: StarIcon,
  diamond: DiamondIcon,
  cross: PlusIcon,
  'arrow-right': ArrowRightIcon,
  'arrow-left': ArrowLeftIcon,
  'arrow-up': ArrowUpIcon,
  'arrow-down': ArrowDownIcon,
  parallelogram: MoveHorizontalIcon,
  trapezoid: ComponentIcon,
  heart: HeartIcon,
  cloud: CloudIcon,
  'speech-bubble': MessageCircleIcon,
  pill: PillIcon,
  ring: CircleDotIcon,
  semicircle: CircleIcon,
  callout: MessageSquareIcon,
  kite: GemIcon,
  rhombus: DiamondIcon,
  decagon: ComponentIcon,
  heptagon: ComponentIcon,
};

export function priceFieldNote(
  field: import('../../types').PriceField,
  product: Product | null,
  settings: Pick<ProjectSettings, 'vatRate' | 'showUnitPrice'>,
): string {
  if (field === 'priceExVat' || field === 'vatAmount') {
    return settings.vatRate === undefined
      ? 'Set a VAT rate in Project settings to fill this field.'
      : `Worked out from the VAT-inclusive selling price at ${formatVatRate(settings.vatRate)} VAT.`;
  }
  if (field === 'unitPrice' && !settings.showUnitPrice) {
    return 'Turn on Show unit price in Project settings to fill this field.';
  }
  if (field === 'multiBuyPrice' || field === 'multiBuyUnit') {
    if (!product)
      return "Filled from the bound product's multi-buy deal, formatted with the project currency.";
    return product.multiBuy
      ? `Filled from the multi-buy deal on ${product.name}.`
      : `${product.name} has no multi-buy deal yet. Add a deal price in the Products panel to fill this field.`;
  }
  if (!product) return 'Filled from the bound product, formatted with the project currency.';
  // Only the selling and was price have an amount field in this section.
  return field === 'price' || field === 'oldPrice'
    ? `Filled from ${product.name}. Changing an amount here updates that product everywhere.`
    : `Filled from ${product.name}.`;
}

export function symbologyName(symbology: Symbology): string {
  return SYMBOLOGY_OPTIONS.find((option) => option.id === symbology)?.name ?? symbology;
}

export function symbologyHint(symbology: Symbology): string {
  return SYMBOLOGY_OPTIONS.find((option) => option.id === symbology)?.hint ?? '';
}

export const percent = (value: number): string => `${Math.round(value * 100)}%`;

const DEFAULT_TEXT_STROKE: TextStroke = { color: '#000000', widthMm: 0.4 };

const DEFAULT_SHADOW: DropShadow = {
  dxMm: 0.6,
  dyMm: 0.6,
  blurMm: 0.8,
  color: 'rgba(0,0,0,0.45)',
};

const DEFAULT_GRADIENT_TO = '#ffffff';

export function effectsSummary(entries: ReadonlyArray<[string, boolean]>): string | undefined {
  const active = entries.filter(([, on]) => on).map(([name]) => name);
  return active.length > 0 ? active.join(' · ') : 'None';
}

/** `toggled` marks a change made by the section's on/off switch. */
export type EffectChange<T> = (next: T | undefined, toggled?: boolean) => void;

export interface StyleControlsProps {
  style: TextStyle;
  rtlHint?: boolean | undefined;
  /**
   * `control` names a discrete control (a toggle when `state` is set) so a
   * single element gives it an undo step of its own; a selection ignores it.
   */
  onPatch(value: Partial<TextStyle>, control?: string, state?: boolean): void;
}

export function OutlineFields({
  stroke,
  onChange,
}: {
  stroke: TextStroke | undefined;
  onChange: EffectChange<TextStroke>;
}): JSX.Element {
  return (
    <div className="inspector__subsection">
      <ToggleRow
        label="Outline"
        checked={Boolean(stroke)}
        onChange={(on) => onChange(on ? { ...DEFAULT_TEXT_STROKE } : undefined, true)}
      />
      {stroke && (
        <div className="inspector__nested">
          <ColorField
            label="Outline colour"
            value={stroke.color}
            onChange={(color) => onChange({ ...stroke, color })}
          />
          <div className="inspector-grid">
            <NumberField
              label="Width"
              unit="mm"
              value={stroke.widthMm}
              step={0.05}
              min={0}
              max={3}
              onCommit={(widthMm) => onChange({ ...stroke, widthMm: roundMm(widthMm, 0.05) })}
            />
          </div>
        </div>
      )}
    </div>
  );
}

export function ShadowFields({
  shadow,
  onChange,
}: {
  shadow: DropShadow | undefined;
  onChange: EffectChange<DropShadow>;
}): JSX.Element {
  return (
    <div className="inspector__subsection">
      <ToggleRow
        label="Shadow"
        checked={Boolean(shadow)}
        onChange={(on) => onChange(on ? { ...DEFAULT_SHADOW } : undefined, true)}
      />
      {shadow && (
        <div className="inspector__nested">
          <ColorField
            label="Shadow colour"
            value={shadow.color}
            onChange={(color) =>
              onChange({
                ...shadow,
                color: withColorOpacity(color, colorOpacity(shadow.color)),
              })
            }
          />
          <div className="inspector-grid">
            <NumberField
              label="Offset X"
              unit="mm"
              value={shadow.dxMm}
              step={0.1}
              min={-20}
              max={20}
              onCommit={(dxMm) => onChange({ ...shadow, dxMm: roundMm(dxMm) })}
            />
            <NumberField
              label="Offset Y"
              unit="mm"
              value={shadow.dyMm}
              step={0.1}
              min={-20}
              max={20}
              onCommit={(dyMm) => onChange({ ...shadow, dyMm: roundMm(dyMm) })}
            />
            <NumberField
              label="Blur"
              unit="mm"
              value={shadow.blurMm}
              step={0.1}
              min={0}
              max={20}
              onCommit={(blurMm) => onChange({ ...shadow, blurMm: roundMm(blurMm) })}
            />
            <NumberField
              label="Opacity"
              unit="%"
              ariaLabel="Shadow opacity (%)"
              value={Math.round(colorOpacity(shadow.color) * 100)}
              step={1}
              min={0}
              max={100}
              onCommit={(next) =>
                onChange({
                  ...shadow,
                  color: withColorOpacity(shadow.color, next / 100),
                })
              }
            />
          </div>
        </div>
      )}
    </div>
  );
}

export function RadiusField({
  radiusMm,
  patch,
}: {
  radiusMm: number | undefined;
  patch(value: { radiusMm: number }): void;
}): JSX.Element {
  return (
    <NumberField
      label="Corner radius"
      unit="mm"
      value={radiusMm ?? 0}
      min={0}
      max={30}
      onCommit={(next) => patch({ radiusMm: roundMm(next) })}
    />
  );
}

export function BoxFields({
  box,
  textColor,
  onChange,
}: {
  box: TextBox | undefined;
  /** Picks a first box colour the text stays readable on. */
  textColor: string;
  onChange: EffectChange<TextBox>;
}): JSX.Element {
  return (
    <div className="inspector__subsection">
      <ToggleRow
        label="Background box"
        hint={box ? undefined : 'Fills the frame behind the text'}
        checked={Boolean(box)}
        onChange={(on) => onChange(on ? defaultTextBox(textColor) : undefined, true)}
      />
      {box && (
        <div className="inspector__nested">
          <ColorField
            label="Box colour"
            value={box.fill}
            onChange={(fill) => onChange({ ...box, fill })}
          />
          <div className="inspector-grid">
            <NumberField
              label="Padding"
              unit="mm"
              value={box.paddingMm}
              step={0.5}
              min={0}
              max={10}
              onCommit={(paddingMm) => onChange({ ...box, paddingMm: roundMm(paddingMm) })}
            />
            <RadiusField
              radiusMm={box.radiusMm}
              patch={({ radiusMm }) => onChange({ ...box, radiusMm })}
            />
          </div>
        </div>
      )}
    </div>
  );
}

export function GradientFields({
  gradient,
  fallbackFrom,
  onChange,
}: {
  gradient: Gradient | undefined;
  fallbackFrom: string;
  onChange: EffectChange<Gradient>;
}): JSX.Element {
  const [draft, setDraft] = useState(gradient);
  useEffect(() => setDraft(gradient), [gradient]);

  const apply = (next: Gradient | undefined, toggled?: boolean) => {
    setDraft(next);
    onChange(next, toggled);
  };

  return (
    <div className="inspector__subsection">
      <ToggleRow
        label="Gradient"
        hint={draft ? undefined : 'Blend two colours across the fill'}
        checked={Boolean(draft)}
        onChange={(on) =>
          apply(
            on ? { from: fallbackFrom, to: DEFAULT_GRADIENT_TO, angleDeg: 90 } : undefined,
            true,
          )
        }
      />
      {draft && (
        <div className="inspector__nested">
          <div className="inspector-toolbar">
            <div
              className="inspector__gradient-preview"
              style={{ background: cssGradient(draft), flex: 1, margin: 0 }}
              aria-hidden="true"
            />
            <IconButton
              title="Swap colours"
              onClick={() => apply({ ...draft, from: draft.to, to: draft.from })}
            >
              <ArrowLeftRightIcon size={14} />
            </IconButton>
          </div>
          <ColorField
            label="From"
            value={draft.from}
            onChange={(from) => apply({ ...draft, from })}
          />
          <ColorField label="To" value={draft.to} onChange={(to) => apply({ ...draft, to })} />
          <SliderRow
            label="Angle"
            value={draft.angleDeg}
            min={0}
            max={360}
            step={1}
            onChange={(angleDeg) => apply({ ...draft, angleDeg })}
            format={(value) => `${Math.round(value)}°`}
          />
        </div>
      )}
    </div>
  );
}

export function strokeSummary(stroke: Stroke | undefined): string {
  if (!stroke) return 'None';
  return `${formatFieldValue(stroke.widthMm, 0.1, 'mm')} mm ${stroke.dash ?? 'solid'}`;
}

export function StrokeFields({
  stroke,
  onPatch,
}: {
  stroke: Stroke;
  /** `control` names a discrete control, such as the dash picker. */
  onPatch(next: Stroke, control?: string): void;
}): JSX.Element {
  return (
    <>
      <ColorField
        label="Stroke colour"
        value={stroke.color}
        onChange={(color) => onPatch({ ...stroke, color })}
      />
      <div className="inspector-grid">
        <NumberField
          label="Width"
          unit="mm"
          value={stroke.widthMm}
          step={0.1}
          min={0.1}
          max={6}
          onCommit={(widthMm) => onPatch({ ...stroke, widthMm: roundMm(widthMm) })}
        />
        <label className="field">
          <span>Dash</span>
          <select
            value={stroke.dash ?? 'solid'}
            onChange={(event) =>
              onPatch({ ...stroke, dash: event.target.value as Stroke['dash'] }, 'dash')
            }
          >
            <option value="solid">Solid</option>
            <option value="dashed">Dashed</option>
            <option value="dotted">Dotted</option>
          </select>
        </label>
      </div>
    </>
  );
}

/** Wires the shared style controls to one element's undo history. */
export function elementStylePatch(
  update: ProjectState['updateElementStyle'],
  nodeId: string,
  elementId: string,
): StyleControlsProps['onPatch'] {
  return (value, control, state) =>
    update(nodeId, elementId, value, control ? controlKey(control, elementId, state) : undefined);
}

/** Sets or clears the background box of a text or price element. */
export function useBoxChange(nodeId: string, elementId: string): EffectChange<TextBox> {
  const updateElement = useProjectStore((state) => state.updateElement);
  return (background, toggled) =>
    updateElement(
      nodeId,
      elementId,
      { background },
      toggled ? controlKey('box', elementId, Boolean(background)) : `box:${elementId}`,
    );
}
