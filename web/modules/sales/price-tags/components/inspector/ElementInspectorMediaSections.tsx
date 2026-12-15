import { useRef, useState } from 'react';
import type { JSX } from 'react';
import { Check, Image as ImageIcon, ImagePlus, RotateCcw, TriangleAlert } from 'lucide-react';
import type {
  BarcodeElement,
  ImageAdjust,
  ImageElement,
  LineElement,
  Product,
  QrElement,
  ShapeElement,
  Symbology,
} from '../../types';
import { useProjectStore } from '../../store/projectStore';
import { DEFAULT_SHAPE_STROKE } from '../../lib/bulkStyle';
import { SYMBOLOGY_OPTIONS, isValidBarcode, repairCheckDigit } from '../../lib/barcode';
import { QR_EC_OPTIONS } from '../../lib/qr';
import { isNeutralAdjust } from '../../lib/imageAdjust';
import { hasPathOutline, SHAPE_KIND_IDS } from '../../lib/shapePath';
import { importImageFile } from '../../lib/imageImport';
import { codeSourceValue } from '../../lib/labelRender';
import {
  ColorField,
  InspectorSection,
  NumberField,
  Segmented,
  SliderRow,
  ToggleRow,
} from './controls';
import { SHAPE_LABELS, controlKey, drawsShadow } from './inspectorMath';
import {
  GradientFields,
  RadiusField,
  SHAPE_ICONS,
  ShadowFields,
  StrokeFields,
  effectsSummary,
  percent,
  strokeSummary,
  symbologyHint,
  symbologyName,
} from './ElementInspectorShared';

const CODE_SOURCE_OPTIONS = [
  { value: 'barcode', label: 'Barcode' },
  { value: 'sku', label: 'SKU' },
  { value: 'literal', label: 'Custom' },
] as const;

interface CodeFieldsProps {
  element: BarcodeElement | QrElement;
  /** `key` gives a discrete control an undo step of its own. */
  patch(value: Partial<BarcodeElement | QrElement>, key?: string): void;
}

function CodeValueFields({ element, patch }: CodeFieldsProps): JSX.Element {
  const qr = element.type === 'qrcode';
  return (
    <>
      <div className="field">
        <span>Value from</span>
        <Segmented
          ariaLabel={qr ? 'QR value source' : 'Barcode value source'}
          value={element.source}
          onChange={(source) => patch({ source }, controlKey('source', element.id))}
          options={CODE_SOURCE_OPTIONS}
        />
      </div>
      {element.source === 'literal' && (
        <label className="field">
          <span>Custom value</span>
          <input
            type="text"
            value={element.literal ?? ''}
            placeholder={qr ? 'https://…' : undefined}
            spellCheck={false}
            onChange={(event) => patch({ literal: event.target.value })}
          />
        </label>
      )}
    </>
  );
}

function CodeColours({ element, patch }: CodeFieldsProps): JSX.Element {
  return (
    <InspectorSection id="code-colours" title="Colours">
      <ColorField
        label={element.type === 'qrcode' ? 'Modules' : 'Bars'}
        value={element.color}
        onChange={(color) => patch({ color })}
      />
      <ColorField
        label="Background"
        value={element.background}
        onChange={(background) => patch({ background })}
      />
    </InspectorSection>
  );
}

export function BarcodeSections({
  nodeId,
  element,
  product,
}: {
  nodeId: string;
  element: BarcodeElement;
  product: Product | null;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);
  const updateProduct = useProjectStore((state) => state.updateProduct);

  const patch = (value: Partial<BarcodeElement>, key?: string) =>
    updateElement(nodeId, element.id, value, key ?? `el:${element.id}`);

  const value = codeSourceValue(element.source, element.literal, product);
  const valid = value !== '' && isValidBarcode(value, element.symbology);
  const fixed = value !== '' && !valid ? repairCheckDigit(value, element.symbology) : null;

  const applyFix = () => {
    if (!fixed) return;
    if (element.source === 'literal') {
      patch({ literal: fixed }, controlKey('check-digit', element.id));
    } else if (product) {
      updateProduct(product.id, element.source === 'barcode' ? { barcode: fixed } : { sku: fixed });
    }
  };

  return (
    <>
      <InspectorSection id="barcode" title="Barcode" summary={symbologyName(element.symbology)}>
        <label className="field">
          <span>Symbology</span>
          <select
            value={element.symbology}
            onChange={(event) =>
              patch(
                { symbology: event.target.value as Symbology },
                controlKey('symbology', element.id),
              )
            }
          >
            {SYMBOLOGY_OPTIONS.map((option) => (
              <option key={option.id} value={option.id}>
                {option.name}
              </option>
            ))}
          </select>
        </label>
        <p className="inspector__note">{symbologyHint(element.symbology)}</p>
        <CodeValueFields element={element} patch={patch} />
        {value === '' ? (
          <p className="inspector__note">
            {element.source === 'literal'
              ? 'Type a value to encode.'
              : product
                ? 'The bound product has no value for this field yet.'
                : 'Bind a product to this design to fill the barcode.'}
          </p>
        ) : (
          <div
            className={`inspector__validation ${valid ? 'is-valid' : 'is-invalid'}`}
            role="status"
          >
            {valid ? <Check size={14} /> : <TriangleAlert size={14} />}
            <span>
              {valid
                ? `Valid ${symbologyName(element.symbology)}`
                : `Not a valid ${symbologyName(element.symbology)} value`}
            </span>
            {fixed && (
              <button
                type="button"
                className="button button--small"
                onClick={applyFix}
                title={`Changes the code to ${fixed}`}
              >
                Set check digit to {fixed.slice(-1)}
              </button>
            )}
          </div>
        )}
        <ToggleRow
          label="Show digits under bars"
          checked={element.showText}
          onChange={(showText) =>
            patch({ showText }, controlKey('show-digits', element.id, showText))
          }
        />
        <ToggleRow
          label="Quiet zone"
          hint="Blank margin scanners need either side"
          checked={element.quietZone}
          onChange={(quietZone) =>
            patch({ quietZone }, controlKey('quiet-zone', element.id, quietZone))
          }
        />
      </InspectorSection>
      <CodeColours element={element} patch={patch} />
    </>
  );
}

export function QrSections({
  nodeId,
  element,
  product,
}: {
  nodeId: string;
  element: QrElement;
  product: Product | null;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);

  const patch = (value: Partial<QrElement>, key?: string) =>
    updateElement(nodeId, element.id, value, key ?? `el:${element.id}`);

  const value = codeSourceValue(element.source, element.literal, product);

  return (
    <>
      <InspectorSection id="qrcode" title="QR code" summary={`Error correction ${element.ecLevel}`}>
        <CodeValueFields element={element} patch={patch} />
        {value === '' && (
          <p className="inspector__note">
            {element.source === 'literal'
              ? 'Type a value to encode.'
              : product
                ? 'The bound product has no value for this field yet.'
                : 'Bind a product to this design to fill the QR code.'}
          </p>
        )}
        <div className="inspector-grid inspector-grid--wide-first">
          <label className="field">
            <span>Error correction</span>
            <select
              value={element.ecLevel}
              onChange={(event) =>
                patch(
                  { ecLevel: event.target.value as QrElement['ecLevel'] },
                  controlKey('ec-level', element.id),
                )
              }
            >
              {QR_EC_OPTIONS.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.id} — {option.name}
                </option>
              ))}
            </select>
          </label>
          <NumberField
            label="Margin"
            unit="modules"
            ariaLabel="Quiet margin (modules)"
            value={element.margin}
            step={1}
            min={0}
            max={4}
            onCommit={(margin) => patch({ margin: Math.round(margin) })}
          />
        </div>
      </InspectorSection>
      <CodeColours element={element} patch={patch} />
    </>
  );
}

const FIT_LABELS: Record<ImageElement['fit'], string> = {
  contain: 'Contain',
  cover: 'Cover',
  fill: 'Fill',
};

export function ImageSections({
  nodeId,
  element,
}: {
  nodeId: string;
  element: ImageElement;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const boundProduct = useProjectStore((state) => {
    const node = state.nodes.find((candidate) => candidate.id === nodeId);
    return node?.data.productId ? (state.products[node.data.productId] ?? null) : null;
  });
  const fileInput = useRef<HTMLInputElement>(null);
  const [imageError, setImageError] = useState<string | null>(null);
  const [working, setWorking] = useState(false);

  const patch = (value: Partial<ImageElement>, key?: string) =>
    updateElement(nodeId, element.id, value, key ?? `el:${element.id}`);

  const replaceImage = async (file: File | undefined) => {
    if (!file) return;
    setWorking(true);
    try {
      const imported = await importImageFile(file);
      if (boundProduct && element.src === '') {
        updateProduct(boundProduct.id, { imageSrc: imported.src });
      } else {
        patch({ src: imported.src }, controlKey('replace-image', element.id));
      }
      setImageError(null);
    } catch (error) {
      setImageError(error instanceof Error ? error.message : 'Could not import that image.');
    } finally {
      setWorking(false);
    }
  };

  const isPlaceholder = element.src === '' && !boundProduct?.imageSrc;
  const preview = element.src || boundProduct?.imageSrc || '';

  return (
    <>
      <InspectorSection id="image" title="Image" summary={FIT_LABELS[element.fit]}>
        <div className="inspector-image">
          <span className="inspector-image__thumb">
            {preview ? <img src={preview} alt="" /> : <ImageIcon size={18} aria-hidden="true" />}
          </span>
          <div className="inspector-image__body">
            <button
              type="button"
              className="button button--small inspector__image-button"
              onClick={() => fileInput.current?.click()}
              disabled={working}
            >
              <ImagePlus size={14} />
              {working
                ? 'Preparing image…'
                : isPlaceholder
                  ? 'Fill photo placeholder'
                  : 'Replace image'}
            </button>
            {isPlaceholder && (
              <p className="inspector__note">
                A photo placeholder. Add an image without changing its layout.
              </p>
            )}
            {element.src === '' && boundProduct?.imageSrc ? (
              <p className="inspector__note">
                Using the photo for {boundProduct.name}. Replacing it updates this product
                everywhere.{' '}
                <button
                  type="button"
                  className="lp-note__action"
                  onClick={(event) => {
                    event.currentTarget
                      .closest('.inspector-image__body')
                      ?.querySelector<HTMLButtonElement>('.inspector__image-button')
                      ?.focus();
                    updateProduct(boundProduct.id, { imageSrc: undefined });
                  }}
                >
                  Remove product photo
                </button>
              </p>
            ) : null}
          </div>
        </div>
        <input
          ref={fileInput}
          type="file"
          accept="image/png,image/jpeg,image/webp"
          hidden
          onChange={(event) => {
            void replaceImage(event.target.files?.[0]);
            event.target.value = '';
          }}
        />
        {imageError ? (
          <p className="inspector__error" role="alert">
            {imageError}
          </p>
        ) : null}
        <div className="field">
          <span>Fit</span>
          <Segmented
            ariaLabel="Image fit"
            value={element.fit}
            onChange={(fit) => patch({ fit }, controlKey('fit', element.id))}
            options={[
              { value: 'contain', label: FIT_LABELS.contain },
              { value: 'cover', label: FIT_LABELS.cover },
              { value: 'fill', label: FIT_LABELS.fill },
            ]}
          />
        </div>
        <div className="inspector-grid">
          <RadiusField radiusMm={element.radiusMm} patch={patch} />
        </div>
      </InspectorSection>
      <ImageAdjustSection
        adjust={element.adjust}
        onChange={(adjust, control, state) =>
          updateElement(
            nodeId,
            element.id,
            { adjust },
            control ? controlKey(control, element.id, state) : `adjust:${element.id}`,
          )
        }
      />
    </>
  );
}

const NEUTRAL_ADJUST: ImageAdjust = {
  brightness: 1,
  contrast: 1,
  saturation: 1,
  grayscale: 0,
};

function ImageAdjustSection({
  adjust,
  onChange,
}: {
  adjust: ImageAdjust | undefined;
  /** `control` names a discrete control, as for the typography toggles. */
  onChange(next: ImageAdjust | undefined, control?: string, state?: boolean): void;
}): JSX.Element {
  const current = adjust ?? NEUTRAL_ADJUST;
  const original = isNeutralAdjust(adjust);
  // A photo tuned back to neutral stores no adjustment, as exports treat it.
  const patch = (value: Partial<ImageAdjust>, control?: string, state?: boolean) => {
    const next = { ...current, ...value };
    onChange(isNeutralAdjust(next) ? undefined : next, control, state);
  };

  return (
    <InspectorSection
      id="adjust"
      title="Adjustments"
      summary={original ? 'Original' : 'Edited'}
      actions={
        <button
          type="button"
          className="button button--small"
          disabled={original}
          onClick={() => onChange(undefined, 'adjust-reset')}
        >
          <RotateCcw size={13} />
          Reset
        </button>
      }
    >
      <SliderRow
        label="Brightness"
        value={current.brightness}
        min={0.5}
        max={1.5}
        step={0.01}
        onChange={(brightness) => patch({ brightness })}
        format={percent}
      />
      <SliderRow
        label="Contrast"
        value={current.contrast}
        min={0.5}
        max={1.5}
        step={0.01}
        onChange={(contrast) => patch({ contrast })}
        format={percent}
      />
      <SliderRow
        label="Saturation"
        value={current.saturation}
        min={0.5}
        max={1.5}
        step={0.01}
        onChange={(saturation) => patch({ saturation })}
        format={percent}
      />
      <SliderRow
        label="Greyscale"
        value={current.grayscale}
        min={0}
        max={1}
        step={0.01}
        onChange={(grayscale) => patch({ grayscale })}
        format={percent}
      />
      <ToggleRow
        label="Flip horizontal"
        checked={current.flipH ?? false}
        onChange={(flipH) => patch({ flipH: flipH || undefined }, 'flip-h', flipH)}
      />
      <ToggleRow
        label="Flip vertical"
        checked={current.flipV ?? false}
        onChange={(flipV) => patch({ flipV: flipV || undefined }, 'flip-v', flipV)}
      />
    </InspectorSection>
  );
}

export function ShapeSections({
  nodeId,
  element,
}: {
  nodeId: string;
  element: ShapeElement;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);

  const patch = (value: Partial<ShapeElement>, key?: string) =>
    updateElement(nodeId, element.id, value, key ?? `el:${element.id}`);
  const control = (name: string, state?: boolean) => controlKey(name, element.id, state);

  return (
    <>
      <InspectorSection id="shape" title="Shape" summary={SHAPE_LABELS[element.shape]}>
        <div className="field">
          <span>Kind</span>
          <Segmented
            ariaLabel="Shape kind"
            value={element.shape}
            onChange={(shape) => patch({ shape }, control('kind'))}
            options={SHAPE_KIND_IDS.filter(
              // A custom outline only comes from a template or badge; it cannot be drawn here.
              (kind) => kind !== 'path' || hasPathOutline(element),
            ).map((kind) => {
              const KindIcon = SHAPE_ICONS[kind];
              return {
                value: kind,
                title: SHAPE_LABELS[kind],
                icon: <KindIcon size={14} />,
              };
            })}
          />
        </div>
        {element.shape === 'path' && (
          <p className="inspector__note">
            A custom outline from a template or badge. Pick another kind to swap it out; Custom
            shape brings it back.
          </p>
        )}
        {element.shape === 'pill' && (
          <p className="inspector__note">
            Full corner radius applied automatically. Resize to change the capsule proportions.
          </p>
        )}
        {element.shape === 'ring' && (
          <p className="inspector__note">
            A hollow circle. Adjust the stroke width below to control the ring thickness.
          </p>
        )}
        {(element.shape === 'rect' ||
          element.shape === 'callout' ||
          element.shape === 'starburst') && (
          <div className="inspector-grid">
            {(element.shape === 'rect' || element.shape === 'callout') && (
              <RadiusField radiusMm={element.radiusMm} patch={patch} />
            )}
            {element.shape === 'starburst' && (
              <NumberField
                label="Points"
                value={element.points ?? 12}
                step={1}
                min={5}
                max={24}
                onCommit={(points) => patch({ points: Math.round(points) })}
              />
            )}
          </div>
        )}
      </InspectorSection>
      <InspectorSection
        id="fill"
        title="Fill"
        summary={element.gradient ? 'Gradient' : element.fill.toUpperCase()}
      >
        <ColorField label="Colour" value={element.fill} onChange={(fill) => patch({ fill })} />
        <GradientFields
          gradient={element.gradient}
          fallbackFrom={element.fill}
          onChange={(gradient, toggled) =>
            patch({ gradient }, toggled ? control('gradient', Boolean(gradient)) : undefined)
          }
        />
      </InspectorSection>
      <InspectorSection id="stroke" title="Stroke" summary={strokeSummary(element.stroke)}>
        <ToggleRow
          label="Outline"
          checked={Boolean(element.stroke)}
          onChange={(on) =>
            patch({ stroke: on ? { ...DEFAULT_SHAPE_STROKE } : undefined }, control('outline', on))
          }
        />
        {element.stroke && (
          <div className="inspector__nested">
            <StrokeFields
              stroke={element.stroke}
              onPatch={(stroke, name) => patch({ stroke }, name ? control(name) : undefined)}
            />
          </div>
        )}
      </InspectorSection>
      <InspectorSection
        id="effects"
        title="Effects"
        defaultOpen={false}
        summary={effectsSummary([['Shadow', drawsShadow(element.shadow)]])}
      >
        <ShadowFields
          shadow={element.shadow}
          onChange={(shadow, toggled) =>
            patch({ shadow }, toggled ? control('shadow', Boolean(shadow)) : undefined)
          }
        />
      </InspectorSection>
    </>
  );
}

export function LineSections({
  nodeId,
  element,
}: {
  nodeId: string;
  element: LineElement;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);

  const patch = (value: Partial<LineElement>, key?: string) =>
    updateElement(nodeId, element.id, value, key ?? `el:${element.id}`);

  return (
    <InspectorSection id="line" title="Line" summary={strokeSummary(element.stroke)}>
      <div className="field">
        <span>Orientation</span>
        <Segmented
          ariaLabel="Line orientation"
          value={element.orientation}
          onChange={(orientation) => patch({ orientation }, controlKey('orientation', element.id))}
          options={[
            { value: 'horizontal', label: 'Horizontal' },
            { value: 'vertical', label: 'Vertical' },
          ]}
        />
      </div>
      <StrokeFields
        stroke={element.stroke}
        onPatch={(stroke, name) =>
          patch({ stroke }, name ? controlKey(name, element.id) : undefined)
        }
      />
    </InspectorSection>
  );
}
