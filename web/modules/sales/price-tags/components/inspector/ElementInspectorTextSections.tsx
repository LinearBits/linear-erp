import { useRef } from 'react';
import type { JSX } from 'react';
import type { PriceElement, PriceField, PriceStyle, Product, TextElement } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import {
  BINDING_TOKENS,
  tokenExample,
  usedTokens,
  variableTokens,
  type BindingContext,
  type BindingToken,
} from '../../lib/bindings';
import type { ModifierHelp } from '../../lib/tokenModifiers';
import { addModifier } from './tokenModifierModel';
import { TokenModifierSheet } from './TokenModifierSheet';
import { containsArabic, getFont, resolveFontToken, resolveTextDirection } from '../../lib/fonts';
import { CURRENCIES } from '../../lib/pricing';
import { PriceInput } from '../products/PriceInput';
import { InspectorSection, Segmented, SliderRow, ToggleRow } from './controls';
import { controlKey } from './inspectorMath';
import { elementStylePatch, percent, priceFieldNote, useBoxChange } from './ElementInspectorShared';
import { TextEffectsSection, TypographySection } from './TypographySection';

export { TypographySection };

const PRICE_FIELD_LABELS: Record<PriceField, string> = {
  price: 'Selling price',
  oldPrice: 'Was price',
  unitPrice: 'Unit price',
  saveAmount: 'You save',
  pricePerPack: 'Price per pack',
  multiBuyPrice: 'Multi-buy deal',
  multiBuyUnit: 'Multi-buy unit price',
  priceExVat: 'Price before VAT',
  vatAmount: 'VAT amount',
};

const PRICE_FIELDS: readonly PriceField[] = [
  'price',
  'oldPrice',
  'unitPrice',
  'saveAmount',
  'pricePerPack',
  'multiBuyPrice',
  'multiBuyUnit',
  'priceExVat',
  'vatAmount',
];

/** Fields that print a suffix such as "/kg" or "each", sized by Cents size. */
const SUFFIX_PRICE_FIELDS: ReadonlySet<PriceField> = new Set([
  'unitPrice',
  'pricePerPack',
  'multiBuyPrice',
  'multiBuyUnit',
]);

const TOKEN_GROUPS: ReadonlyArray<{
  id: BindingToken['group'];
  label: string;
}> = [
  { id: 'product', label: 'Product' },
  { id: 'price', label: 'Price' },
  { id: 'store', label: 'Store and date' },
];

/** One line of the picker, shortened; `fallback` when the field has nothing. */
function exampleText(value: string, fallback: string): string {
  const chars = Array.from(value.replace(/\s+/g, ' ').trim());
  if (chars.length === 0) return fallback;
  return chars.length > 32 ? `${chars.slice(0, 32).join('')}…` : chars.join('');
}

export function TextSections({
  nodeId,
  element,
  product,
}: {
  nodeId: string;
  element: TextElement;
  product: Product | null;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);
  const updateElementStyle = useProjectStore((state) => state.updateElementStyle);
  const settings = useProjectStore((state) => state.settings);
  const variables = settings.variables;

  const setContent = (content: string, key = `content:${element.id}`) =>
    updateElement(nodeId, element.id, { content }, key);
  // An inserted field or modifier is an undo step apart from the typing.
  const insertKey = controlKey('insert', element.id);
  const rtlHint = containsArabic(element.content) || usedTokens(element.content).includes('nameAr');
  const direction = resolveTextDirection(
    element.content,
    element.style.rtl ?? (rtlHint ? true : undefined),
  );
  const editorFont = getFont(resolveFontToken(element.style.fontToken, element.content));
  // The picker quotes what this element would print, read exactly as the
  // canvas reads it, so it never advertises a price the tag will not carry.
  const exampleCtx: BindingContext = {
    product,
    settings,
    arabicNumerals: element.style.rtl === true || containsArabic(element.content),
  };
  const onPatch = elementStylePatch(updateElementStyle, nodeId, element.id);
  const onBox = useBoxChange(nodeId, element.id);

  const contentRef = useRef<HTMLTextAreaElement>(null);
  const caret = useRef<{ start: number; end: number } | null>(null);

  const selectInContent = (start: number, end: number) => {
    caret.current = { start, end };
    requestAnimationFrame(() => {
      const area = contentRef.current;
      if (!area) return;
      area.focus();
      area.setSelectionRange(start, end);
    });
  };

  const insertToken = (id: string) => {
    const token = `{${id}}`;
    const content = element.content;
    const start = Math.min(caret.current?.start ?? content.length, content.length);
    const end = Math.min(caret.current?.end ?? content.length, content.length);
    setContent(content.slice(0, start) + token + content.slice(end), insertKey);
    const cursor = start + token.length;
    selectInContent(cursor, cursor);
  };

  const insertModifier = (help: ModifierHelp) => {
    const edit = addModifier(
      element.content,
      caret.current?.start ?? element.content.length,
      help,
      variables,
    );
    if (!edit) return;
    setContent(edit.content, insertKey);
    selectInContent(edit.selectionStart, edit.selectionEnd);
  };

  return (
    <>
      <InspectorSection id="content" title="Content">
        <label className="field">
          <span>Text</span>
          <textarea
            ref={contentRef}
            rows={3}
            value={element.content}
            onSelect={(event) => {
              caret.current = {
                start: event.currentTarget.selectionStart,
                end: event.currentTarget.selectionEnd,
              };
            }}
            dir={direction}
            lang={containsArabic(element.content) ? 'ar' : undefined}
            style={{
              direction,
              fontFamily: editorFont.cssStack,
              textAlign:
                direction === 'rtl' && element.style.align === 'left'
                  ? 'right'
                  : element.style.align,
              unicodeBidi: 'plaintext',
            }}
            onChange={(event) => setContent(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Insert field</span>
          <select
            value=""
            onChange={(event) => {
              if (event.target.value) insertToken(event.target.value);
            }}
          >
            <option value="">Choose a field to insert…</option>
            {TOKEN_GROUPS.map((group) => (
              <optgroup key={group.id} label={group.label}>
                {BINDING_TOKENS.filter((token) => token.group === group.id).map((token) => (
                  <option key={token.id} value={token.id}>
                    {token.label} — {exampleText(tokenExample(token, exampleCtx), 'not set')}
                  </option>
                ))}
              </optgroup>
            ))}
            <optgroup label="Project variables">
              {variables && variables.length > 0 ? (
                variableTokens(variables).map((token) => (
                  <option key={token.id} value={token.id}>
                    {token.label} — {exampleText(token.example, 'no value yet')}
                  </option>
                ))
              ) : (
                <option value="" disabled>
                  None yet — add them in the Project panel
                </option>
              )}
            </optgroup>
          </select>
        </label>
        <TokenModifierSheet
          content={element.content}
          variables={variables}
          onAdd={insertModifier}
        />
      </InspectorSection>
      <TypographySection style={element.style} rtlHint={rtlHint} onPatch={onPatch} />
      <TextEffectsSection
        style={element.style}
        onPatch={onPatch}
        box={element.background}
        onBox={onBox}
      />
    </>
  );
}

export function PriceSections({
  nodeId,
  element,
  product,
}: {
  nodeId: string;
  element: PriceElement;
  product: Product | null;
}): JSX.Element {
  const updateElement = useProjectStore((state) => state.updateElement);
  const updateElementStyle = useProjectStore((state) => state.updateElementStyle);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const currency = useProjectStore((state) => state.settings.currency);
  const vatRate = useProjectStore((state) => state.settings.vatRate);
  const showUnitPrice = useProjectStore((state) => state.settings.showUnitPrice);
  const onBox = useBoxChange(nodeId, element.id);

  const patchPriceStyle = (value: Partial<PriceStyle>, control?: string, state?: boolean) =>
    updateElement(
      nodeId,
      element.id,
      { style: { ...element.style, ...value } },
      control ? controlKey(control, element.id, state) : `style:${element.id}`,
    );
  const onPatch = elementStylePatch(updateElementStyle, nodeId, element.id);
  const fieldOptions = PRICE_FIELDS.includes(element.field)
    ? PRICE_FIELDS
    : [...PRICE_FIELDS, element.field];
  const currencyLabel = {
    symbol: 'Symbol',
    code: 'Code',
    word: 'Word',
    none: 'No currency',
  }[element.style.currencyDisplay];
  const { centsStyle } = element.style;
  // Cents size scales raised cents and the suffix some fields print.
  const centsSizeOff = centsStyle !== 'superscript' && !SUFFIX_PRICE_FIELDS.has(element.field);

  return (
    <>
      <InspectorSection id="price" title="Price" summary={PRICE_FIELD_LABELS[element.field]}>
        <label className="field">
          <span>Shows</span>
          <select
            value={element.field}
            onChange={(event) => {
              const field = event.target.value as PriceField;
              updateElement(nodeId, element.id, { field }, controlKey('field', element.id));
            }}
          >
            {fieldOptions.map((field) => (
              <option key={field} value={field}>
                {PRICE_FIELD_LABELS[field]}
              </option>
            ))}
          </select>
        </label>
        {product && element.field === 'price' ? (
          <PriceInput
            label={`Price (${CURRENCIES[currency].code})`}
            minor={product.price}
            currency={currency}
            required
            onCommit={(minor) => {
              if (minor !== undefined) updateProduct(product.id, { price: minor });
            }}
          />
        ) : null}
        {product && element.field === 'oldPrice' ? (
          <PriceInput
            label={`Was price (${CURRENCIES[currency].code})`}
            minor={product.oldPrice}
            currency={currency}
            onCommit={(minor) => updateProduct(product.id, { oldPrice: minor })}
          />
        ) : null}
        <p className="inspector__note">
          {priceFieldNote(element.field, product, { vatRate, showUnitPrice })}
        </p>
      </InspectorSection>
      <TypographySection style={element.style} onPatch={onPatch} />
      <InspectorSection id="currency" title="Currency & cents" summary={currencyLabel}>
        <div className="field">
          <span>Currency</span>
          <Segmented
            ariaLabel="Currency display"
            value={element.style.currencyDisplay}
            onChange={(currencyDisplay) =>
              patchPriceStyle(
                currencyDisplay === 'word' && element.style.currencyPosition === 'before'
                  ? { currencyDisplay, currencyPosition: 'after' }
                  : { currencyDisplay },
                'currency',
              )
            }
            options={[
              { value: 'symbol', label: 'Symbol' },
              { value: 'code', label: 'Code' },
              { value: 'word', label: 'Word' },
              { value: 'none', label: 'None' },
            ]}
          />
        </div>
        <div className="field">
          <span>Position</span>
          <Segmented
            ariaLabel="Currency position"
            value={element.style.currencyPosition}
            disabled={element.style.currencyDisplay === 'none'}
            onChange={(currencyPosition) =>
              patchPriceStyle({ currencyPosition }, 'currency-position')
            }
            options={[
              { value: 'before', label: 'Before' },
              { value: 'after', label: 'After' },
            ]}
          />
        </div>
        <div className="field">
          <span>Cents</span>
          <Segmented
            ariaLabel="Cents style"
            value={centsStyle}
            onChange={(next) => patchPriceStyle({ centsStyle: next }, 'cents')}
            options={[
              { value: 'superscript', label: 'Raised' },
              { value: 'inline', label: 'Inline' },
              { value: 'hidden', label: 'Hidden' },
            ]}
          />
        </div>
        <ToggleRow
          label="Hide .00 cents"
          checked={element.style.hideZeroCents ?? false}
          disabled={centsStyle === 'hidden'}
          onChange={(hideZeroCents) =>
            patchPriceStyle({ hideZeroCents }, 'hide-zero-cents', hideZeroCents)
          }
        />
        <SliderRow
          label="Cents size"
          value={element.style.centsScale}
          min={0.4}
          max={0.8}
          step={0.05}
          disabled={centsSizeOff}
          hint={centsSizeOff ? 'Applies to raised cents' : undefined}
          onChange={(centsScale) => patchPriceStyle({ centsScale })}
          format={percent}
        />
        <ToggleRow
          label="Arabic numerals (٠١٢)"
          checked={element.style.arabicNumerals ?? false}
          onChange={(arabicNumerals) =>
            patchPriceStyle({ arabicNumerals }, 'arabic-numerals', arabicNumerals)
          }
        />
      </InspectorSection>
      <TextEffectsSection
        style={element.style}
        onPatch={onPatch}
        box={element.background}
        onBox={onBox}
      />
    </>
  );
}
