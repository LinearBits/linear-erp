import { useRef, useState } from 'react';
import type { JSX } from 'react';
import { ImageIcon, ImagePlusIcon, RotateCcwIcon } from 'lucide-react';
import type { ImageAdjust, ImageElement, LineElement, ShapeElement } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { DEFAULT_SHAPE_STROKE } from '../../lib/bulkStyle';
import { isNeutralAdjust } from '../../lib/imageAdjust';
import { hasPathOutline, SHAPE_KIND_IDS } from '../../lib/shapePath';
import { importImageFile } from '../../lib/imageImport';
import {
  ColorField,
  InspectorSection,
  NumberField,
  Segmented,
  SliderRow,
  ToggleRow,
} from './controls';
import { SHAPE_LABELS, controlKey, drawsShadow } from './inspectorMath';
import { BarcodeSections, QrSections } from './ElementInspectorCodeSections';
import {
  GradientFields,
  RadiusField,
  SHAPE_ICONS,
  ShadowFields,
  StrokeFields,
  effectsSummary,
  percent,
  strokeSummary,
} from './ElementInspectorShared';

export { BarcodeSections, QrSections };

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
              tabIndex={working ? -1 : 0}
              type="button"
              className="button button--small inspector__image-button"
              onClick={() => fileInput.current?.click()}
              disabled={working}
            >
              <ImagePlusIcon size={14} />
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
                  tabIndex={0}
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
          tabIndex={original ? -1 : 0}
          type="button"
          className="button button--small"
          disabled={original}
          onClick={() => onChange(undefined, 'adjust-reset')}
        >
          <RotateCcwIcon size={13} />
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
