import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react';
import { CopyIcon, ImageIcon, ImagePlusIcon, PackageIcon, Trash2Icon, XIcon } from 'lucide-react';
import type { Product } from '../../lib/types';
import { leaveFieldThen, useModalDialog } from '../../hooks/useModalDialog';
import { useProjectStore } from '../../store/projectStore';
import {
  chargedPrice,
  discountPercent,
  MIN_DEAL_QTY,
  multiBuySavings,
  savingsAmount,
} from '../../lib/pricing';
import { copiesFor } from '../../lib/sheetItems';
import { importImageFile } from '../../lib/imageImport';
import { tooltipProps } from '../app/useTooltip';
import {
  isoDay,
  productCopy,
  productIssues,
  resolveCopiesDraft,
  resolveDealQty,
  resolvePackQty,
} from './productList';
import { FieldMessage } from './PriceInput';
import { ProductEditPricingColumn } from './ProductEditPricingColumn';
import { PHOTO_ACCEPT, photoFileProblem } from '../design/designPanelModel';
import './products.css';
import type { JSX } from 'react';

export interface ProductEditDialogProps {
  open: boolean;
  productId: string | null;
  onClose(): void;
  onDeleted?: ((removed: Product) => void) | undefined;
  onDuplicated?: ((newId: string) => void) | undefined;
}

export function ProductEditDialog({
  open,
  productId,
  onClose,
  onDeleted,
  onDuplicated,
}: ProductEditDialogProps): JSX.Element | null {
  const photoInputRef = useRef<HTMLInputElement>(null);
  const nameInputRef = useRef<HTMLInputElement>(null);

  const product = useProjectStore((state) => (productId ? state.products[productId] : null));
  const products = useProjectStore((state) => state.products);
  const currency = useProjectStore((state) => state.settings.currency);
  const locale = useProjectStore((state) => state.settings.locale);
  const settings = useProjectStore((state) => state.settings);
  const sheet = useProjectStore((state) => state.sheet);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const removeProducts = useProjectStore((state) => state.removeProducts);
  const addProduct = useProjectStore((state) => state.addProduct);

  const dialogRef = useModalDialog<HTMLDivElement>(
    Boolean(open && product),
    leaveFieldThen(onClose),
    nameInputRef,
  );

  const baseId = useId();
  const [photoWorking, setPhotoWorking] = useState(false);
  const [photoError, setPhotoError] = useState<string | null>(null);

  // Pack draft
  const [packDraft, setPackDraft] = useState(() =>
    product?.packQty === undefined ? '' : String(product.packQty),
  );
  const [packFocused, setPackFocused] = useState(false);

  // Sizes draft
  const [sizesDraft, setSizesDraft] = useState(() =>
    product?.sizes ? product.sizes.join(', ') : '',
  );

  // Copies draft
  const [copiesDraft, setCopiesDraft] = useState(() =>
    product?.copies === undefined ? '' : String(product.copies),
  );
  const [copiesFocused, setCopiesFocused] = useState(false);

  // Deal qty draft
  const deal = product?.multiBuy;
  const [dealQtyDraft, setDealQtyDraft] = useState(() =>
    deal?.qty ? String(deal.qty) : String(MIN_DEAL_QTY),
  );
  const [dealQtyFocused, setDealQtyFocused] = useState(false);

  useEffect(() => {
    if (product && !packFocused) {
      setPackDraft(product.packQty === undefined ? '' : String(product.packQty));
    }
  }, [product?.packQty, packFocused, product]);

  useEffect(() => {
    if (product) {
      setSizesDraft(product.sizes ? product.sizes.join(', ') : '');
    }
  }, [product?.sizes, product]);

  useEffect(() => {
    if (product && !copiesFocused) {
      setCopiesDraft(product.copies === undefined ? '' : String(product.copies));
    }
  }, [product?.copies, copiesFocused, product]);

  useEffect(() => {
    if (deal && !dealQtyFocused) {
      setDealQtyDraft(String(deal.qty));
    }
  }, [deal?.qty, dealQtyFocused, deal]);

  useEffect(() => {
    if (open && product) {
      window.requestAnimationFrame(() => {
        nameInputRef.current?.focus();
        nameInputRef.current?.select();
      });
    }
    // Focus the name once per product opened, not on every edit to it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, product?.id]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const item of Object.values(products)) {
      if (item.category?.trim()) set.add(item.category.trim());
    }
    return [...set].sort();
  }, [products]);

  if (!open || !product) return null;

  const issues = productIssues(product, isoDay(new Date()), {
    charmEnding: settings.charmEnding,
    currency: settings.currency,
  });
  const charged = chargedPrice(product, settings);
  const discount =
    product.oldPrice !== undefined ? discountPercent(product.oldPrice, charged) : null;
  const saving = product.oldPrice !== undefined ? savingsAmount(product.oldPrice, charged) : null;

  const dealSavings = multiBuySavings({ ...product, price: charged });

  const currentCopies = copiesFor(product, sheet.copiesPerProduct);

  const commitPackQty = () => {
    const clean = resolvePackQty(packDraft);
    setPackDraft(clean === undefined ? '' : String(clean));
    if (clean !== product.packQty) updateProduct(product.id, { packQty: clean });
  };

  const commitSizes = () => {
    const list = sizesDraft
      .split(/[,/;|]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const clean = list.length > 0 ? list : undefined;
    updateProduct(product.id, { sizes: clean });
  };

  const commitCopies = (...given: [copies?: number | undefined]) => {
    const clean = given.length > 0 ? given[0] : resolveCopiesDraft(copiesDraft, product.copies);
    setCopiesDraft(clean === undefined ? '' : String(clean));
    if (clean !== product.copies) updateProduct(product.id, { copies: clean });
  };

  const commitDealQty = () => {
    const currentQty = deal?.qty ?? MIN_DEAL_QTY;
    const clean = resolveDealQty(dealQtyDraft, currentQty);
    setDealQtyDraft(String(clean));
    if (deal && clean !== deal.qty) {
      updateProduct(product.id, { multiBuy: { ...deal, qty: clean } });
    }
  };

  const choosePhoto = async (file: File | undefined) => {
    if (!file) return;
    const problem = photoFileProblem(file);
    if (problem) {
      setPhotoError(problem);
      return;
    }
    setPhotoError(null);
    setPhotoWorking(true);
    try {
      const imported = await importImageFile(file);
      updateProduct(product.id, { imageSrc: imported.src });
    } catch (importError) {
      setPhotoError(
        importError instanceof Error ? importError.message : 'Could not import that image.',
      );
    } finally {
      setPhotoWorking(false);
    }
  };

  const handleDuplicate = () => {
    const copyId = addProduct(productCopy(product, products));
    onClose();
    if (onDuplicated) onDuplicated(copyId);
  };

  const handleDelete = () => {
    const copy = { ...product };
    removeProducts([product.id]);
    onClose();
    if (onDeleted) onDeleted(copy);
  };

  const handleKeyDown = (event: ReactKeyboardEvent) => {
    if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
      event.preventDefault();
      onClose();
    }
  };

  return (
    <div
      className="dialog-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog dialog--wide product-edit-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${baseId}-dialog-title`}
        onKeyDown={handleKeyDown}
      >
        <div className="dialog__header">
          <div className="product-edit-dialog__header-copy">
            <span className="product-edit-dialog__header-badge" aria-hidden="true">
              <PackageIcon size={16} />
            </span>
            <div>
              <h2 id={`${baseId}-dialog-title`}>
                {product.name.trim() ? product.name : 'Edit Product'}
              </h2>
              <span className="dialog__subtitle">
                Configure pricing, barcodes, imagery, and campaign details
              </span>
            </div>
          </div>
          <button
            type="button"
            className="dialog__close"
            onClick={onClose}
            aria-label="Close dialog"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} aria-hidden="true" />
          </button>
        </div>

        <div className="dialog__body product-edit-dialog__body">
          <div className="product-edit-dialog__columns">
            {/* Column 1: Identity, Merchandising, Notes */}
            <div className="product-edit-dialog__col">
              <fieldset className="product-form__group">
                <legend>Identity &amp; Description</legend>
                <label className="field">
                  <span>Name (Primary)</span>
                  <input
                    ref={nameInputRef}
                    type="text"
                    value={product.name}
                    aria-invalid={Boolean(issues.name)}
                    aria-describedby={issues.name ? `${baseId}-name-err` : undefined}
                    onChange={(event) => updateProduct(product.id, { name: event.target.value })}
                  />
                  {issues.name ? (
                    <FieldMessage id={`${baseId}-name-err`} tone="error">
                      {issues.name}
                    </FieldMessage>
                  ) : null}
                </label>

                <label className="field">
                  <span>Arabic name (optional)</span>
                  <input
                    type="text"
                    dir="rtl"
                    lang="ar"
                    placeholder="اسم المنتج بالعربي"
                    value={product.nameAr ?? ''}
                    onChange={(event) =>
                      updateProduct(product.id, {
                        nameAr: event.target.value || undefined,
                      })
                    }
                  />
                </label>

                <div className="field-row">
                  <label className="field">
                    <span>Category</span>
                    <input
                      type="text"
                      list={`${baseId}-cat-list`}
                      placeholder="e.g. Dairy, Apparel"
                      value={product.category ?? ''}
                      onChange={(event) =>
                        updateProduct(product.id, {
                          category: event.target.value || undefined,
                        })
                      }
                    />
                    <datalist id={`${baseId}-cat-list`}>
                      {categories.map((cat) => (
                        <option key={cat} value={cat} />
                      ))}
                    </datalist>
                  </label>

                  <label className="field">
                    <span>Brand</span>
                    <input
                      type="text"
                      placeholder="e.g. Acme, Nestle"
                      value={product.brand ?? ''}
                      onChange={(event) =>
                        updateProduct(product.id, {
                          brand: event.target.value || undefined,
                        })
                      }
                    />
                  </label>
                </div>

                <div className="field-row">
                  <label className="field">
                    <span>Origin</span>
                    <input
                      type="text"
                      placeholder="e.g. Egypt, Italy"
                      value={product.origin ?? ''}
                      onChange={(event) =>
                        updateProduct(product.id, {
                          origin: event.target.value || undefined,
                        })
                      }
                    />
                  </label>

                  <label className="field">
                    <span>Sizes (run)</span>
                    <input
                      type="text"
                      placeholder="S, M, L, XL"
                      value={sizesDraft}
                      onChange={(event) => setSizesDraft(event.target.value)}
                      onBlur={commitSizes}
                      onKeyDown={(event) => {
                        if (event.key === 'Enter') commitSizes();
                      }}
                    />
                  </label>
                </div>

                <label className="field">
                  <span>Merchandising Note / Badge</span>
                  <input
                    type="text"
                    dir="auto"
                    placeholder="e.g. Limit 4 per customer, 100% Organic"
                    value={product.note ?? ''}
                    onChange={(event) =>
                      updateProduct(product.id, {
                        note: event.target.value || undefined,
                      })
                    }
                  />
                </label>
              </fieldset>

              <fieldset className="product-form__group">
                <legend>Photo &amp; Visuals</legend>
                <div className="photo-field__row">
                  <span className="photo-field__thumb" aria-hidden="true">
                    {product.imageSrc ? (
                      <img src={product.imageSrc} alt="" />
                    ) : (
                      <ImageIcon size={18} />
                    )}
                  </span>
                  <div className="product-edit-dialog__photo-actions">
                    <button
                      tabIndex={photoWorking ? -1 : 0}
                      type="button"
                      className="button button--small"
                      disabled={photoWorking}
                      onClick={() => photoInputRef.current?.click()}
                    >
                      <ImagePlusIcon size={14} aria-hidden="true" />
                      {photoWorking
                        ? 'Optimizing photo…'
                        : product.imageSrc
                          ? 'Replace photo…'
                          : 'Upload photo…'}
                    </button>
                    {product.imageSrc && !photoWorking ? (
                      <button
                        tabIndex={0}
                        type="button"
                        className="button button--small button--subtle"
                        onClick={() => {
                          updateProduct(product.id, { imageSrc: undefined });
                          setPhotoError(null);
                        }}
                      >
                        Remove photo
                      </button>
                    ) : null}
                    <input
                      ref={photoInputRef}
                      type="file"
                      accept={PHOTO_ACCEPT}
                      hidden
                      onChange={(event) => {
                        void choosePhoto(event.target.files?.[0]);
                        event.target.value = '';
                      }}
                    />
                  </div>
                </div>
                {photoError ? (
                  <FieldMessage id={`${baseId}-photo-err`} tone="error">
                    {photoError}
                  </FieldMessage>
                ) : null}
              </fieldset>
            </div>

            {/* Column 2: Pricing, Deals, Codes, Dates */}
            <ProductEditPricingColumn
              baseId={baseId}
              product={product}
              currency={currency}
              locale={locale}
              issues={issues}
              discount={discount}
              saving={saving}
              dealSavings={dealSavings}
              currentCopies={currentCopies}
              defaultCopies={sheet.copiesPerProduct}
              packDraft={packDraft}
              dealQtyDraft={dealQtyDraft}
              copiesDraft={copiesDraft}
              onPackDraftChange={setPackDraft}
              onPackFocusChange={setPackFocused}
              onCommitPackQty={commitPackQty}
              onDealQtyDraftChange={setDealQtyDraft}
              onDealQtyFocusChange={setDealQtyFocused}
              onCommitDealQty={commitDealQty}
              onCopiesDraftChange={setCopiesDraft}
              onCopiesFocusChange={setCopiesFocused}
              onCommitCopies={commitCopies}
              onUpdate={(patch) => updateProduct(product.id, patch)}
            />
          </div>
        </div>

        <div className="dialog__footer product-edit-dialog__footer">
          <button
            tabIndex={0}
            type="button"
            className="button button--subtle"
            onClick={handleDuplicate}
          >
            <CopyIcon size={14} aria-hidden="true" />
            Duplicate
          </button>
          <button
            tabIndex={0}
            type="button"
            className="button button--danger"
            onClick={handleDelete}
          >
            <Trash2Icon size={14} aria-hidden="true" />
            Delete
          </button>
          <div className="product-edit-dialog__footer-spacer" />
          <button tabIndex={0} type="button" className="button button--primary" onClick={onClose}>
            Done
          </button>
        </div>
      </div>
    </div>
  );
}
