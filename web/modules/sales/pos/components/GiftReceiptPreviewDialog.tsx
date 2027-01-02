import { useMemo } from 'react';
import { GiftIcon, PrinterIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { PrintHtmlPreview } from '@erp/components/PrintHtmlPreview';
import { buildGiftReceiptHtml, printGiftReceipt, type ShareableReceipt } from '../lib/receiptShare';

/**
 * Always previews a price-hidden Gift Receipt (with its embedded Code 128
 * barcode) before printing so cashiers can verify items and reference numbers.
 */
export function GiftReceiptPreviewDialog({
  receipt,
  onClose,
}: {
  readonly receipt: ShareableReceipt | null;
  readonly onClose: () => void;
}) {
  const html = useMemo(() => (receipt ? buildGiftReceiptHtml(receipt) : ''), [receipt]);
  if (!receipt) return null;
  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      title="Gift receipt preview"
      subtitle={
        receipt.invoiceNumber ? `Ref ${receipt.invoiceNumber} · Prices hidden` : 'Prices hidden'
      }
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <GiftIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          <ErpDialogCancel>Close</ErpDialogCancel>
          <Btn
            size="sm"
            variant="primary"
            icon={<PrinterIcon className="size-3.5" />}
            onClick={() => printGiftReceipt(receipt)}
          >
            Print gift receipt
          </Btn>
        </>
      }
    >
      <PrintHtmlPreview
        title="Gift receipt print preview"
        badge="Gift receipt · Barcode"
        html={html}
        maxWidth="22rem"
        hint="Prices are omitted; the barcode links back to the original sale for exchanges."
      />
    </ErpDialog>
  );
}
