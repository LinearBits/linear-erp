import { useRef } from 'react';
import { PrinterIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { printElement } from '@erp/components/printFrame';
import { Sheet } from '@erp/components/Sheet';
import { productTypeLabel } from '../lib/product';
import { Barcode } from './Barcode';
import { ProductThumb } from './ProductThumb';

/**
 * Clean printable Product Spec Card sheet (ported from archived linear-erp
 * `PrintProductCard.tsx`) with image/monogram, SKU, Code 128 barcode, price,
 * category, and description.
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
  const cardRef = useRef<HTMLDivElement>(null);
  const name = str(product['name']) || 'Unnamed product';
  const sku = str(product['sku']);
  const barcode = str(product['barcode']) || sku;
  const description = str(product['description']);
  const price = formatMoney(num(product['price']), currency);

  return (
    <Sheet
      open={open}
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
            onClick={() => {
              if (cardRef.current) printElement(cardRef.current, `${name} — Product card`);
            }}
          >
            Print card
          </Btn>
        </>
      }
    >
      <div
        ref={cardRef}
        className="mx-auto max-w-md rounded-xl border border-edge bg-panel p-5 text-ink shadow-sm"
      >
        <div className="flex items-start gap-4">
          <span className="size-20 shrink-0 overflow-hidden rounded-lg border border-edge bg-panel2">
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
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {productTypeLabel(product['product_type'])}
              </span>
            </div>
            <h3 className="mt-1 text-base font-semibold text-ink">{name}</h3>
            {categoryName && <p className={cn(chromeText.xs, 'text-ink3')}>{categoryName}</p>}
          </div>
        </div>

        <div className="mt-4 flex items-baseline justify-between border-y border-edge/70 py-3">
          <div>
            <p className={cn(chromeText.xs, 'tracking-wide text-ink3 uppercase')}>Price</p>
            <p className="text-xl font-bold text-ink tabular-nums">
              {price}
              {unit && (
                <span className={cn(chromeText.xs, 'font-normal text-ink3')}> / {unit}</span>
              )}
            </p>
          </div>
          {sku && (
            <div className="text-end">
              <p className={cn(chromeText.xs, 'tracking-wide text-ink3 uppercase')}>SKU</p>
              <p className={cn(chromeText.sm, 'font-mono font-semibold text-ink')}>{sku}</p>
            </div>
          )}
        </div>

        {description && (
          <p className={cn(chromeText.xs, 'mt-3 whitespace-pre-line text-ink2')}>{description}</p>
        )}

        {barcode && (
          <div className="mt-4 flex flex-col items-center rounded-lg border border-edge/70 bg-white p-3">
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
    </Sheet>
  );
}
