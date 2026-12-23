import { useCallback, useId, useMemo, useState } from 'react';
import type { JSX } from 'react';
import { Wand2Icon } from 'lucide-react';
import { countOf, formatCount } from '@erp/kit/format';
import { usePopoverDismiss } from '../../hooks/usePopoverDismiss';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import { MAX_PRINT_COPIES } from '../../lib/sheetMath';
import { DraftNumberInput } from '../sheet/DraftNumberInput';
import { generatedTagCount, printTagCount } from './productList';

export function GeneratePopover({
  selectedIds,
  onDone,
}: {
  selectedIds: readonly string[];
  onDone(generated: number): void;
}): JSX.Element {
  const titleId = useId();
  const dismiss = useCallback(() => onDone(0), [onDone]);
  const popoverRef = usePopoverDismiss<HTMLDivElement>(dismiss);
  const nodes = useProjectStore((state) => state.nodes);
  const editingLabelId = useProjectStore((state) => state.editingLabelId);
  const sheet = useProjectStore((state) => state.sheet);
  const setSheet = useProjectStore((state) => state.setSheet);
  const generateBatch = useProjectStore((state) => state.generateBatch);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const ordered = useMemo(
    () => orderedProducts({ products, productOrder }),
    [products, productOrder],
  );

  const [baseNodeId, setBaseNodeId] = useState(() => editingLabelId ?? nodes[0]?.id ?? '');
  const [replace, setReplace] = useState(false);
  const [scope, setScope] = useState(() => (selectedIds.length > 0 ? 'selected' : 'all'));

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const product of ordered) {
      if (product.category) set.add(product.category);
    }
    return [...set].sort();
  }, [ordered]);

  const baseNode = nodes.find((node) => node.id === baseNodeId) ?? nodes[0];
  const earlierTags = baseNode ? generatedTagCount(nodes, baseNode.id) : 0;
  const replacing = replace && earlierTags > 0;
  const selectedSet = new Set(selectedIds);
  const effectiveScope = scope === 'selected' && selectedIds.length === 0 ? 'all' : scope;
  const productIds = ordered
    .filter((product) =>
      effectiveScope === 'selected'
        ? selectedSet.has(product.id)
        : effectiveScope === 'all' || product.category === effectiveScope,
    )
    .map((product) => product.id);
  const sheetTags = printTagCount(products, productIds, sheet.copiesPerProduct);

  return (
    <div ref={popoverRef} className="generate-popover" role="group" aria-labelledby={titleId}>
      <p id={titleId} className="generate-popover__title">
        <Wand2Icon size={13} aria-hidden="true" />
        Generate tags
      </p>
      <label className="field">
        <span>Base design</span>
        <select value={baseNode?.id ?? ''} onChange={(event) => setBaseNodeId(event.target.value)}>
          {nodes.map((node) => (
            <option key={node.id} value={node.id}>
              {node.data.name} — {node.data.size.widthMm}×{node.data.size.heightMm} mm
            </option>
          ))}
        </select>
      </label>
      {/* Each on its own row: side by side, "All products (10)" was cut short. */}
      <label className="field">
        <span>Products</span>
        <select value={effectiveScope} onChange={(event) => setScope(event.target.value)}>
          {selectedIds.length > 0 ? (
            <option value="selected">Selected ({formatCount(selectedIds.length)})</option>
          ) : null}
          <option value="all">All products ({formatCount(ordered.length)})</option>
          {categories.map((category) => (
            <option key={category} value={category}>
              {category}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        <span>Default copies per product</span>
        <DraftNumberInput
          min={1}
          max={MAX_PRINT_COPIES}
          integer
          step={1}
          value={sheet.copiesPerProduct}
          onCommit={(next) => setSheet({ copiesPerProduct: next })}
        />
      </label>
      {earlierTags > 0 ? (
        <label className="generate-popover__check">
          <input
            type="checkbox"
            checked={replacing}
            onChange={(event) => setReplace(event.target.checked)}
          />
          Replace the {countOf(earlierTags, 'tag')} generated from this design
        </label>
      ) : null}
      <p className="generate-popover__summary">
        Adds {countOf(productIds.length, 'tag')} to the canvas
        {replacing ? ` in place of ${countOf(earlierTags, 'earlier tag')}` : ''}
        {sheetTags !== productIds.length ? ` · ${formatCount(sheetTags)} on the print sheet` : ''}.
      </p>
      <div className="generate-popover__buttons">
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          onClick={() => onDone(0)}
        >
          Cancel
        </button>
        <button
          tabIndex={0}
          type="button"
          className="button button--small button--primary"
          disabled={!baseNode || productIds.length === 0}
          onClick={() => {
            if (!baseNode) return;
            generateBatch(baseNode.id, productIds, { replace: replacing });
            onDone(productIds.length);
          }}
        >
          Generate {countOf(productIds.length, 'tag')}
        </button>
      </div>
    </div>
  );
}
