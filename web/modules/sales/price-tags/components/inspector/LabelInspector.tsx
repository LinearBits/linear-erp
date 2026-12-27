import { useMemo, useState } from 'react';
import {
  CopyIcon,
  CopyPlusIcon,
  FlipHorizontal2Icon,
  LayersIcon,
  MousePointerClickIcon,
  PenLineIcon,
  SquareDashedIcon,
  TagIcon,
  Trash2Icon,
} from 'lucide-react';
import type { LabelBackground, LabelSize, PunchHole } from '../../lib/types';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import {
  CUSTOM_SIZE_LIMITS,
  LABEL_SIZES,
  getLabelSize,
  groupSizes,
  makeLabelSize,
} from '../../catalog/sizes';
import { formatMoney } from '../../lib/pricing';
import { roundMm } from '../../lib/units';
import { GradientFields } from './ElementInspectorShared';
import {
  ColorField,
  InspectorEmpty,
  InspectorHeader,
  InspectorSection,
  NumberField,
  Segmented,
  ToggleRow,
} from './controls';
import { formatDimensions, formatNumber, labelSizeMeta } from './inspectorMath';
import {
  CUSTOM_SIZE_CHOICE,
  duplicateSize,
  readRefitOnResize,
  sizeChoice,
  writeRefitOnResize,
} from './labelInspectorModel';
import { MIRROR_DESCRIPTION, MIRROR_LABEL } from '../editor/editorChrome';
import type { JSX } from 'react';

const SIZE_GROUPS = groupSizes(LABEL_SIZES);

const DEFAULT_PUNCH: PunchHole = {
  diameterMm: 5,
  offsetMm: 7,
  align: 'center',
};

/** The catalog sizes, grouped as every size picker shows them. */
function SizeOptions(): JSX.Element {
  return (
    <>
      {SIZE_GROUPS.map((group) => (
        <optgroup key={group.id} label={group.name}>
          {group.sizes.map((size) => (
            <option key={size.id} value={size.id}>
              {size.name}
            </option>
          ))}
        </optgroup>
      ))}
    </>
  );
}

interface LabelInspectorProps {
  nodeId: string;
}

export function LabelInspector({ nodeId }: LabelInspectorProps): JSX.Element {
  const node = useProjectStore((state) => state.nodes.find((entry) => entry.id === nodeId));
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const settings = useProjectStore((state) => state.settings);
  const editing = useProjectStore((state) => state.editingLabelId === nodeId);
  const siblingCount = useProjectStore((state) => {
    const current = state.nodes.find((entry) => entry.id === nodeId);
    if (!current || !current.data.templateId) return 0;
    let count = 0;
    for (const other of state.nodes) {
      if (other.id !== nodeId && other.data.templateId === current.data.templateId) count += 1;
    }
    return count;
  });
  const updateLabel = useProjectStore((state) => state.updateLabel);
  const bindProduct = useProjectStore((state) => state.bindProduct);
  const duplicateLabel = useProjectStore((state) => state.duplicateLabel);
  const mirrorLabel = useProjectStore((state) => state.mirrorLabel);
  const deleteNodes = useProjectStore((state) => state.deleteNodes);
  const resizeLabel = useProjectStore((state) => state.resizeLabel);
  const resizeCopy = useProjectStore((state) => state.resizeCopy);
  const setEditingLabel = useProjectStore((state) => state.setEditingLabel);
  const applyDesignToSiblings = useProjectStore((state) => state.applyDesignToSiblings);
  const [refit, setRefit] = useState(readRefitOnResize);

  const productList = useMemo(
    () => orderedProducts({ products, productOrder }),
    [products, productOrder],
  );

  const patchBackground = (value: Partial<LabelBackground>, commitKey?: string) => {
    const current = useProjectStore.getState().nodes.find((entry) => entry.id === nodeId);
    if (!current) return;
    updateLabel(nodeId, { background: { ...current.data.background, ...value } }, commitKey);
  };

  const patchPunchHole = (value: Partial<PunchHole>) => {
    const current = useProjectStore.getState().nodes.find((entry) => entry.id === nodeId);
    if (!current || !current.data.punchHole) return;
    updateLabel(nodeId, { punchHole: { ...current.data.punchHole, ...value } });
  };

  if (!node)
    return (
      <InspectorEmpty icon={<SquareDashedIcon size={18} />} title="This design no longer exists">
        It may have been deleted or undone. Pick another design on the canvas.
      </InspectorEmpty>
    );

  const { data } = node;
  const { value: sizeValue, isCustom: isCustomSize, name: sizeName } = sizeChoice(data.size);
  const hasBorder = Boolean(data.background.borderColor);
  const boundProduct = data.productId ? (products[data.productId] ?? null) : null;

  const applySize = (size: LabelSize) => resizeLabel(nodeId, size, { refit });

  const onSizeChange = (id: string) => {
    applySize(
      id === CUSTOM_SIZE_CHOICE
        ? makeLabelSize(null, data.size.widthMm, data.size.heightMm)
        : makeLabelSize(id),
    );
  };

  const changeRefit = (next: boolean) => {
    setRefit(next);
    writeRefitOnResize(next);
  };

  // The copy opens for editing, like one made from the canvas.
  const duplicateAtSize = (choice: string) => {
    if (!choice) return;
    const copyId = resizeCopy(nodeId, duplicateSize(choice, data.size));
    if (copyId) setEditingLabel(copyId);
  };

  const togglePunchHole = (on: boolean) => {
    if (!on) {
      updateLabel(nodeId, { punchHole: undefined });
      return;
    }
    const preset = getLabelSize(data.size.sizeId)?.punchHole ?? DEFAULT_PUNCH;
    updateLabel(nodeId, { punchHole: { ...preset } });
  };

  const backgroundSummary = data.background.gradient
    ? 'Gradient'
    : data.background.fill.toUpperCase();
  const extrasSummary =
    [data.punchHole ? 'Punch hole' : null, data.foldLine ? 'Fold line' : null]
      .filter(Boolean)
      .join(' · ') || 'None';
  const productMeta = boundProduct
    ? [boundProduct.sku ? `SKU ${boundProduct.sku}` : null, boundProduct.barcode ?? null]
        .filter(Boolean)
        .join(' · ')
    : '';

  return (
    <div className="inspector">
      <InspectorHeader
        icon={<TagIcon size={16} />}
        name={data.name}
        placeholder="Untitled design"
        nameLabel="Design name"
        onRename={(name) => {
          if (name !== '') updateLabel(nodeId, { name });
        }}
        meta={labelSizeMeta(sizeName, data.size.widthMm, data.size.heightMm)}
      />

      <div className="inspector-callout">
        <MousePointerClickIcon size={14} aria-hidden="true" />
        <div className="inspector-callout__body">
          {editing ? (
            <p>
              Click an element on the design to edit it. Press <kbd>Esc</kbd> when you are done.
            </p>
          ) : (
            <>
              <p>
                Double-click the design or press <kbd>Enter</kbd> to edit its text, prices and
                images.
              </p>
              <button
                tabIndex={0}
                type="button"
                className="button button--small"
                onClick={() => setEditingLabel(nodeId)}
              >
                <PenLineIcon size={13} />
                Edit elements
              </button>
            </>
          )}
        </div>
      </div>

      <InspectorSection
        id="label.product"
        title="Product"
        summary={boundProduct ? boundProduct.name : 'None'}
      >
        <label className="field">
          <span>Bound product</span>
          <select
            value={data.productId ?? ''}
            onChange={(event) =>
              bindProduct(nodeId, event.target.value === '' ? null : event.target.value)
            }
          >
            <option value="">None — standalone design</option>
            {productList.map((product) => (
              <option key={product.id} value={product.id}>
                {product.name}
              </option>
            ))}
          </select>
        </label>
        {boundProduct ? (
          <div className="inspector-product">
            <div className="inspector-product__text">
              <span className="inspector-product__name" title={boundProduct.name}>
                {boundProduct.name}
              </span>
              {productMeta ? <span className="inspector-product__meta">{productMeta}</span> : null}
            </div>
            <span className="inspector-product__price">
              {formatMoney(boundProduct.price, settings.currency, {
                locale: settings.locale,
              })}
            </span>
          </div>
        ) : (
          <p className="inspector__note">
            {productList.length > 0
              ? 'Bind a product to fill names, prices and codes automatically.'
              : 'Add products in the Products panel, then bind one here.'}
          </p>
        )}
      </InspectorSection>

      <InspectorSection id="label.size" title="Size" summary={sizeName}>
        <label className="field">
          <span>Design size</span>
          <select value={sizeValue} onChange={(event) => onSizeChange(event.target.value)}>
            <SizeOptions />
            <option value={CUSTOM_SIZE_CHOICE}>Custom size</option>
          </select>
        </label>
        {isCustomSize && (
          <div className="inspector-grid">
            <NumberField
              inline
              label="W"
              unit="mm"
              ariaLabel="Width (mm)"
              liveScrub={false}
              value={data.size.widthMm}
              min={CUSTOM_SIZE_LIMITS.minMm}
              max={CUSTOM_SIZE_LIMITS.maxMm}
              onCommit={(widthMm) =>
                applySize(makeLabelSize(null, roundMm(widthMm), data.size.heightMm))
              }
            />
            <NumberField
              inline
              label="H"
              unit="mm"
              ariaLabel="Height (mm)"
              liveScrub={false}
              value={data.size.heightMm}
              min={CUSTOM_SIZE_LIMITS.minMm}
              max={CUSTOM_SIZE_LIMITS.maxMm}
              onCommit={(heightMm) =>
                applySize(makeLabelSize(null, data.size.widthMm, roundMm(heightMm)))
              }
            />
          </div>
        )}
        <ToggleRow
          label="Scale contents to fit"
          hint="Resize the artwork along with the stock"
          checked={refit}
          onChange={changeRefit}
        />
        <label className="field inspector__duplicate-size">
          <span>
            <CopyPlusIcon size={13} aria-hidden="true" />
            Duplicate at size
          </span>
          <select value="" onChange={(event) => duplicateAtSize(event.target.value)}>
            <option value="">Choose a size for the copy…</option>
            <SizeOptions />
            <option value={CUSTOM_SIZE_CHOICE}>
              {`Custom size (${formatDimensions(data.size.widthMm, data.size.heightMm)})`}
            </option>
          </select>
        </label>
      </InspectorSection>

      <InspectorSection id="label.background" title="Background" summary={backgroundSummary}>
        <ColorField
          label="Fill"
          value={data.background.fill}
          onChange={(fill) => patchBackground({ fill }, `bg-fill:${nodeId}`)}
        />
        <GradientFields
          gradient={data.background.gradient}
          fallbackFrom={data.background.fill}
          onChange={(gradient) => {
            if (!gradient || !data.background.gradient) {
              patchBackground({ gradient });
            } else {
              patchBackground({ gradient }, `bg-gradient:${nodeId}`);
            }
          }}
        />
        <div className="inspector__subsection">
          <ToggleRow
            label="Border"
            checked={hasBorder}
            onChange={(on) =>
              patchBackground(
                on
                  ? {
                      borderColor: '#16191d',
                      borderWidthMm: data.background.borderWidthMm ?? 0.3,
                    }
                  : { borderColor: undefined },
              )
            }
          />
          {hasBorder && (
            <div className="inspector__nested">
              <ColorField
                label="Border color"
                value={data.background.borderColor ?? '#16191d'}
                onChange={(borderColor) => patchBackground({ borderColor }, `bg-border:${nodeId}`)}
              />
              <div className="inspector-grid">
                <NumberField
                  label="Width"
                  unit="mm"
                  ariaLabel="Border width (mm)"
                  liveScrub={false}
                  value={data.background.borderWidthMm ?? 0.3}
                  step={0.1}
                  min={0.1}
                  max={5}
                  onCommit={(borderWidthMm) =>
                    patchBackground({ borderWidthMm: roundMm(borderWidthMm) })
                  }
                />
              </div>
            </div>
          )}
        </div>
        <div className="inspector-grid">
          <NumberField
            label="Corner radius"
            unit="mm"
            liveScrub={false}
            value={data.background.radiusMm ?? 0}
            min={0}
            max={30}
            onCommit={(radiusMm) => patchBackground({ radiusMm: roundMm(radiusMm) })}
          />
        </div>
      </InspectorSection>

      <InspectorSection id="label.extras" title="Finishing" summary={extrasSummary}>
        <ToggleRow
          label="Punch hole"
          hint="For hang tags on a string or hook"
          checked={Boolean(data.punchHole)}
          onChange={togglePunchHole}
        />
        {data.punchHole && (
          <div className="inspector__nested">
            <div className="inspector-grid">
              <NumberField
                label="Diameter"
                unit="mm"
                liveScrub={false}
                value={data.punchHole.diameterMm}
                min={2}
                max={12}
                onCommit={(diameterMm) => patchPunchHole({ diameterMm: roundMm(diameterMm) })}
              />
              <NumberField
                label="From top"
                unit="mm"
                liveScrub={false}
                value={data.punchHole.offsetMm}
                min={2}
                max={40}
                onCommit={(offsetMm) => patchPunchHole({ offsetMm: roundMm(offsetMm) })}
              />
            </div>
            <div className="field">
              <span>Hole position</span>
              <Segmented
                ariaLabel="Hole position"
                value={data.punchHole.align}
                onChange={(align) => patchPunchHole({ align })}
                options={[
                  { value: 'left', label: 'Left' },
                  { value: 'center', label: 'Center' },
                  { value: 'right', label: 'Right' },
                ]}
              />
            </div>
          </div>
        )}
        <ToggleRow
          label="Fold line"
          hint="Marks where a tent card folds"
          checked={data.foldLine ?? false}
          onChange={(on) => updateLabel(nodeId, { foldLine: on || undefined })}
        />
      </InspectorSection>

      <InspectorSection id="label.actions" title="Actions">
        <div className="inspector__actions">
          <button
            tabIndex={0}
            type="button"
            className="button button--small"
            onClick={() => duplicateLabel(nodeId)}
          >
            <CopyIcon size={14} />
            Duplicate
          </button>
          <button
            tabIndex={0}
            type="button"
            className="button button--small button--danger"
            onClick={() => deleteNodes([nodeId])}
          >
            <Trash2Icon size={14} />
            Delete
          </button>
        </div>
        <button
          tabIndex={0}
          type="button"
          className="button button--small inspector__wide-button inspector__mirror-button"
          title={MIRROR_DESCRIPTION}
          onClick={() => mirrorLabel(nodeId)}
        >
          <FlipHorizontal2Icon size={14} />
          {MIRROR_LABEL}
        </button>
        {siblingCount > 0 && (
          <>
            <button
              tabIndex={0}
              type="button"
              className="button button--small button--primary inspector__wide-button"
              onClick={() => applyDesignToSiblings(nodeId)}
            >
              <LayersIcon size={14} />
              Apply this design to {formatNumber(siblingCount)} sibling{' '}
              {siblingCount === 1 ? 'design' : 'designs'}
            </button>
            <p className="inspector__note" style={{ marginTop: 6 }}>
              Siblings share this template; their products stay bound.
            </p>
          </>
        )}
      </InspectorSection>
    </div>
  );
}
