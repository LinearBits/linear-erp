import { useCallback, useId, useState } from 'react';
import { FileDownIcon } from 'lucide-react';
import { countOf } from '@erp/kit/format';
import { usePopoverDismiss } from '../../hooks/usePopoverDismiss';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import {
  downloadProductsFile,
  PRODUCTS_EXPORT_FORMATS,
  type ProductsExportFormat,
} from './productsExport';
import type { JSX } from 'react';

/** The file that came out, for the panel's own notice line. */
function exportedNotice(format: ProductsExportFormat, count: number): string {
  const name = PRODUCTS_EXPORT_FORMATS.find((entry) => entry.id === format)?.label ?? 'file';
  return `Saved ${countOf(count, 'product')} as ${name}.`;
}

export function ExportProductsPopover({
  onDone,
}: {
  /** Receives the result line, or null when the popover was simply dismissed. */
  onDone(notice: string | null): void;
}): JSX.Element {
  const titleId = useId();
  const dismiss = useCallback(() => onDone(null), [onDone]);
  const popoverRef = usePopoverDismiss<HTMLDivElement>(dismiss);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const settings = useProjectStore((state) => state.settings);
  const projectName = useProjectStore((state) => state.meta.name);
  const [busy, setBusy] = useState<ProductsExportFormat | null>(null);
  const [error, setError] = useState<string | null>(null);

  const save = (format: ProductsExportFormat) => {
    if (busy) return;
    const list = orderedProducts({ products, productOrder });
    setBusy(format);
    setError(null);
    void downloadProductsFile(
      {
        products: list,
        currency: settings.currency,
        locale: settings.locale,
        projectName,
      },
      format,
    )
      .then(() => onDone(exportedNotice(format, list.length)))
      .catch((cause: unknown) => {
        setBusy(null);
        setError(
          cause instanceof Error && cause.message
            ? cause.message
            : 'That file couldn’t be saved. Try again.',
        );
      });
  };

  return (
    <div
      ref={popoverRef}
      className="generate-popover export-products"
      role="group"
      aria-labelledby={titleId}
    >
      <p id={titleId} className="generate-popover__title">
        <FileDownIcon size={13} aria-hidden="true" />
        Export products
      </p>
      <div className="export-products__list">
        {PRODUCTS_EXPORT_FORMATS.map((entry) => (
          <button
            tabIndex={0}
            key={entry.id}
            type="button"
            className="export-products__option"
            disabled={busy !== null}
            onClick={() => save(entry.id)}
          >
            <entry.icon size={15} aria-hidden="true" />
            <span className="export-products__copy">
              <strong>{entry.label}</strong>
              <small>{busy === entry.id ? 'Saving…' : entry.detail}</small>
            </span>
          </button>
        ))}
      </div>
      {error ? (
        <p className="lp-note lp-note--error" role="alert">
          <span className="lp-note__body">{error}</span>
        </p>
      ) : null}
    </div>
  );
}
