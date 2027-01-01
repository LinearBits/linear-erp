import { useState } from 'react';
import { PrinterIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { ErpColumns, ErpSwitch } from '@erp/components/PageKit';
import { PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { productTypeLabel } from '../lib/product';
import { Barcode } from './Barcode';
import { ProductThumb } from './ProductThumb';

/**
 * Clean printable Product Spec Card sheet with display controls on the left
 * and a live print-ready spec card preview on the right.
 */
export function PrintProductCardSheet({
  open,
  onClose,
  product,
  categoryName,
  unit,
  currency,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly product: ErpRecord;
  readonly categoryName: string | undefined;
  readonly unit: string;
  readonly currency: string | undefined;
}) {
  const name = str(product['name']) || 'Unnamed product';
  const sku = str(product['sku']);
  const barcode = str(product['barcode']) || sku;
  const description = str(product['description']);
  const price = formatMoney(num(product['price']), currency);

  const [showPrice, setShowPrice] = useState(true);
  const [showSku, setShowSku] = useState(true);
  const [showBarcode, setShowBarcode] = useState(true);
  const [showDescription, setShowDescription] = useState(true);

  return (
    <Sheet
      open={open}
      size="xl"
      onClose={onClose}
      title="Product spec card"
      subtitle="Print-ready catalog summary"
      footer={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          <Btn
            variant="primary"
            icon={<PrinterIcon className="size-3.5" />}
            onClick={() => window.print()}
          >
            Print card
          </Btn>
        </>
      }
    >
      <ErpColumns from="md" align="start" template="minmax(0,0.85fr) minmax(0,1.15fr)">
        <div data-print="hide" className="flex flex-col gap-3">
          <p className={cn(chromeText.xs, 'm-0 font-semibold tracking-wide text-ink3 uppercase')}>
            Card options
          </p>
          <div className="flex flex-col gap-2">
            <ErpSwitch label="Show price" checked={showPrice} onChange={setShowPrice} />
            {sku ? <ErpSwitch label="Show SKU" checked={showSku} onChange={setShowSku} /> : null}
            {barcode ? (
              <ErpSwitch label="Show barcode" checked={showBarcode} onChange={setShowBarcode} />
            ) : null}
            {description ? (
              <ErpSwitch
                label="Show description"
                checked={showDescription}
                onChange={setShowDescription}
              />
            ) : null}
          </div>
          <p className={cn(chromeText.xs, 'm-0 border-t border-edge pt-3 text-ink3')}>
            Only the spec card preview on the right is printed.
          </p>
        </div>

        <PrintPreviewPanel badge="Spec card">
          <div className="mx-auto w-full max-w-md rounded-xl border border-neutral-200 bg-white p-5 text-neutral-900 shadow-sm print:border-neutral-300 print:shadow-none">
            <div className="flex items-start gap-4">
              <span className="size-20 shrink-0 overflow-hidden rounded-lg border border-neutral-200 bg-neutral-50">
                <ProductThumb
                  name={name}
                  image={str(product['image_url'])}
                  monogramClassName="text-2xl"
                />
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Chip tone={product['is_active'] === false ? 'default' : 'good'} icon={null}>
                    {product['is_active'] === false ? 'Inactive' : 'Active'}
                  </Chip>
                  <span className={cn(chromeText.xs, 'text-neutral-500')}>
                    {productTypeLabel(product['product_type'])}
                  </span>
                </div>
                <h3 className="mt-1 text-base font-semibold text-neutral-900">{name}</h3>
                {categoryName && (
                  <p className={cn(chromeText.xs, 'text-neutral-500')}>{categoryName}</p>
                )}
              </div>
            </div>

            {(showPrice || (showSku && sku)) && (
              <div className="mt-4 flex items-baseline justify-between border-y border-neutral-200 py-3">
                {showPrice ? (
                  <div>
                    <p className={cn(chromeText.xs, 'tracking-wide text-neutral-500 uppercase')}>
                      Price
                    </p>
                    <p className="text-xl font-bold text-neutral-900 tabular-nums">
                      {price}
                      {unit && (
                        <span className={cn(chromeText.xs, 'font-normal text-neutral-500')}>
                          {' '}
                          / {unit}
                        </span>
                      )}
                    </p>
                  </div>
                ) : (
                  <div />
                )}
                {showSku && sku && (
                  <div className="text-end">
                    <p className={cn(chromeText.xs, 'tracking-wide text-neutral-500 uppercase')}>
                      SKU
                    </p>
                    <p className={cn(chromeText.sm, 'font-mono font-semibold text-neutral-900')}>
                      {sku}
                    </p>
                  </div>
                )}
              </div>
            )}

            {showDescription && description && (
              <p className={cn(chromeText.xs, 'mt-3 whitespace-pre-line text-neutral-700')}>
                {description}
              </p>
            )}

            {showBarcode && barcode && (
              <div className="mt-4 flex flex-col items-center rounded-lg border border-neutral-200 bg-white p-3">
                <Barcode
                  value={barcode}
                  className="h-12 w-full max-w-xs"
                  title={`Barcode ${barcode}`}
                />
                <span className="mt-1 font-mono text-xs tracking-widest text-neutral-800">
                  {barcode}
                </span>
              </div>
            )}
          </div>
        </PrintPreviewPanel>
      </ErpColumns>
    </Sheet>
  );
}
