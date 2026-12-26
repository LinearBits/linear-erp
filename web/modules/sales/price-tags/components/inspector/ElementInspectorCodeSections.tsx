import type { JSX } from 'react';
import { CheckIcon, TriangleAlertIcon } from 'lucide-react';
import type { BarcodeElement, Product, QrElement, Symbology } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { SYMBOLOGY_OPTIONS, isValidBarcode, repairCheckDigit } from '../../lib/barcode';
import { QR_EC_OPTIONS } from '../../lib/qr';
import { codeSourceValue } from '../../lib/labelRender';
import { ColorField, InspectorSection, NumberField, Segmented, ToggleRow } from './controls';
import { controlKey } from './inspectorMath';
import { symbologyHint, symbologyName } from './ElementInspectorShared';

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
            {valid ? <CheckIcon size={14} /> : <TriangleAlertIcon size={14} />}
            <span>
              {valid
                ? `Valid ${symbologyName(element.symbology)}`
                : `Not a valid ${symbologyName(element.symbology)} value`}
            </span>
            {fixed && (
              <button
                tabIndex={0}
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
