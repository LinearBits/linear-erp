import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { PrinterIcon, TagIcon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  ConfirmDialog,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpSwitch, SplitView } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { loadLabelItems } from '../lib/labelReads';
import {
  labelCode,
  labelCount,
  LABEL_PRESETS,
  labelsPerSheet,
  layoutSheets,
  mergeLabelItems,
  parseIdList,
  presetById,
  type LabelItem,
} from '../lib/labels';
import { printCss, LabelSheet, type FaceOptions } from '../components/LabelSheet';
import { AddProductsSection, LabelList, PreviewPane, SheetPager } from './LabelsParts';

const MAX_PRELOAD = 100;

/**
 * `/erp/catalog/labels`: barcode and shelf labels (linear-erp
 * `PrintProductCard` / the barcode sheet). Products are added by search or
 * by link (`?ids=<product ids>`, `?variants=<variant ids>`); a product with
 * variants gets one label per variant. The barcode is Code 128 of the
 * barcode, else the SKU. Printing hides the app and prints only the sheets.
 */
export default function LabelsPage() {
  const toast = useToast();
  const currency = useErpCurrency();
  const [presetId, setPresetId] = useQueryParam('preset', '');
  const [price, setPrice] = useQueryParam('price', '');
  const [sku, setSku] = useQueryParam('sku', '');
  const [skipText, setSkip] = useQueryParam('skip', '');
  const [idsParam] = useQueryParam('ids', '');
  const [variantsParam] = useQueryParam('variants', '');
  const preset = presetById(presetId);
  const perSheet = labelsPerSheet(preset);
  const showPrice = price !== '0';
  const showSku = sku !== '0';
  const skip = Math.max(0, Math.min(perSheet - 1, Math.floor(Number(skipText) || 0)));
  const options = useMemo<FaceOptions>(
    () => ({ showPrice, showSku, currency }),
    [showPrice, showSku, currency],
  );

  const [items, setItems] = useState<readonly LabelItem[]>([]);
  const [removed, setRemoved] = useState<{ item: LabelItem; index: number } | null>(null);
  const [adding, setAdding] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmClear, setConfirmClear] = useState(false);
  const [sheetPick, setSheetPick] = useState({ preset: preset.id, index: 0 });
  const listRef = useRef<HTMLDivElement>(null);

  const preProducts = parseIdList(idsParam, MAX_PRELOAD);
  const preVariants = parseIdList(variantsParam, MAX_PRELOAD);
  const preKey =
    preProducts.length || preVariants.length
      ? `entity:Product:catalog-labels:preload:${preProducts.join(',')}|${preVariants.join(',')}`
      : null;
  const preload = useErpResource(preKey, (signal) =>
    loadLabelItems(preProducts, preVariants, signal),
  );
  const applied = useRef<string | null>(null);
  useEffect(() => {
    if (!preload.data || applied.current === preKey) return;
    applied.current = preKey;
    setItems((current) => mergeLabelItems(current, preload.data ?? []));
  }, [preload.data, preKey]);

  const add = async (products: readonly ErpRecord[]) => {
    if (adding !== null) return;
    const ids = products.map((product) => String(product.id));
    setAdding(ids.length === 1 ? ids[0]! : 'all');
    setError(null);
    try {
      const rows = await loadLabelItems(ids, []);
      if (!rows.length) {
        setError('No labels could be loaded for those products.');
        return;
      }
      setItems((current) => mergeLabelItems(current, rows));
      if (rows.length > 1) toast.push(`Added ${countOf(rows.length, 'label')}`, 'success');
      else if (rows[0]) announce(`Added ${rows[0].name} to the sheet.`);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The product was not added.');
    } finally {
      setAdding(null);
    }
  };

  const setCopies = (key: string, copies: number) =>
    setItems((current) => current.map((it) => (it.key === key ? { ...it, copies } : it)));
  const remove = (item: LabelItem) => {
    setRemoved({ item, index: items.indexOf(item) });
    setItems((current) => current.filter((it) => it.key !== item.key));
    announce(`Removed ${item.variantName ? `${item.name}, ${item.variantName}` : item.name}.`);
  };
  const undoRemove = () => {
    if (!removed) return;
    setItems((current) => {
      if (current.some((it) => it.key === removed.item.key))
        return mergeLabelItems(current, [removed.item]);
      const restored = [...current];
      restored.splice(removed.index, 0, removed.item);
      return restored;
    });
    setRemoved(null);
  };
  const sortLabels = () => {
    setItems((current) =>
      [...current].sort(
        (a, b) => a.name.localeCompare(b.name) || a.variantName.localeCompare(b.variantName),
      ),
    );
    setSheetPick({ preset: preset.id, index: 0 });
  };

  const sheets = useMemo(() => layoutSheets(items, preset, skip), [items, preset, skip]);
  const total = labelCount(items);
  const noCode = labelCount(items.filter((it) => !labelCode(it)));
  const sheetIndex =
    sheetPick.preset === preset.id ? Math.min(sheetPick.index, Math.max(0, sheets.length - 1)) : 0;
  const cells =
    sheets[sheetIndex] ?? Array.from({ length: perSheet }, (): LabelItem | null => null);
  const canPrint = total > 0 && !adding && !preload.loading && !preload.error;
  usePageKeys({ p: { run: () => window.print(), label: 'Print labels' } }, canPrint);

  return (
    <ErpPage
      icon={TagIcon}
      eyebrow="Catalog"
      title="Labels"
      description="Barcode and shelf labels for products and variants, printed on A4 label sheets or a label printer."
      actions={
        <Btn
          variant="primary"
          size="sm"
          disabled={!canPrint}
          aria-keyshortcuts={canPrint ? 'p' : undefined}
          icon={<PrinterIcon className="size-3.5" />}
          onClick={() => window.print()}
        >
          {total > 0 ? `Print ${countOf(total, 'label')}` : 'Print labels'}
        </Btn>
      }
    >
      <style>{printCss(preset)}</style>
      <SplitView
        inspectorTitle="Preview"
        inspectorResetKeys={[preset.id, sheetIndex, showPrice, showSku]}
        width="minmax(20rem, 1fr)"
        inspectorActions={
          sheets.length > 0 ? (
            <SheetPager
              unit={perSheet > 1 ? 'Sheet' : 'Label'}
              page={sheetIndex}
              count={sheets.length}
              onChange={(index) => setSheetPick({ preset: preset.id, index })}
            />
          ) : undefined
        }
        inspector={<PreviewPane cells={cells} preset={preset} options={options} noCode={noCode} />}
      >
        <ErpStack>
          <AddProductsSection adding={adding} onAdd={(products) => void add(products)} />

          <ErpSection
            title="On the sheet"
            count={total > 0 ? total : undefined}
            landmark
            actions={
              <div className="flex flex-wrap gap-1">
                {removed && (
                  <Btn variant="quiet" size="xs" onClick={undoRemove}>
                    Undo removal
                  </Btn>
                )}
                {items.length > 1 && (
                  <Btn variant="quiet" size="xs" onClick={sortLabels}>
                    Sort by name
                  </Btn>
                )}
                {items.length > 0 && (
                  <Btn
                    variant="quiet"
                    size="xs"
                    disabled={Boolean(adding || preload.loading)}
                    onClick={() => setConfirmClear(true)}
                  >
                    Clear
                  </Btn>
                )}
              </div>
            }
          >
            {error && (
              <div className="px-3 pt-3">
                <ErpFormError>{error}</ErpFormError>
              </div>
            )}
            {preload.error && (
              <div className="px-3 pt-3">
                <LoadFailed
                  what="the products you picked"
                  error={preload.error}
                  onRetry={preload.reload}
                />
              </div>
            )}
            {preload.loading && !preload.data && (
              <p className={cn(chromeText.xs, 'px-3 py-2 text-ink3')} role="status">
                Loading the products you picked…
              </p>
            )}
            <LabelList
              items={items}
              boxRef={listRef}
              onCopies={setCopies}
              onRemove={remove}
              onCopiesForAll={(copies) =>
                setItems((current) => current.map((it) => ({ ...it, copies })))
              }
            />
          </ErpSection>

          <ErpSection
            title="Layout"
            padded
            bodyClassName="grid gap-[var(--erp-gap,0.75rem)] sm:grid-cols-2"
          >
            <Field label="Label stock" dense>
              <select
                className={INPUT_CLS}
                value={preset.id}
                onChange={(e) =>
                  setPresetId(e.target.value === LABEL_PRESETS[0]!.id ? null : e.target.value)
                }
              >
                {LABEL_PRESETS.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.label}
                  </option>
                ))}
              </select>
            </Field>
            {perSheet > 1 && (
              <Field
                label="Labels already used on the first sheet"
                hint="Printing starts after them, so a part-used sheet is not wasted."
                dense
              >
                <TextInput
                  type="number"
                  min={0}
                  max={perSheet - 1}
                  inputMode="numeric"
                  value={skip || ''}
                  placeholder="0"
                  onChange={(e) => setSkip(e.target.value === '0' ? null : e.target.value)}
                />
              </Field>
            )}
            <div className="flex flex-col gap-[var(--erp-gap,0.5rem)] sm:col-span-2">
              <ErpSwitch
                label="Show the price"
                checked={showPrice}
                onChange={(on) => setPrice(on ? null : '0')}
              />
              <ErpSwitch
                label="Show the SKU when the barcode is another code"
                checked={showSku}
                onChange={(on) => setSku(on ? null : '0')}
              />
            </div>
          </ErpSection>
        </ErpStack>
      </SplitView>
      <ConfirmDialog
        open={confirmClear}
        title="Clear every label?"
        body={`The ${countOf(total, 'label')} on the sheet will be removed. Products can be added again.`}
        confirmLabel="Clear labels"
        restoreFocusTo={listRef}
        onConfirm={() => {
          setItems([]);
          setRemoved(null);
          setConfirmClear(false);
          announce('Every label was removed from the sheet.');
        }}
        onClose={() => setConfirmClear(false)}
      />
      {canPrint &&
        typeof document !== 'undefined' &&
        createPortal(
          <div className="erp-label-print" aria-hidden="true">
            <PanelBoundary what="the label sheets" bare quiet resetKeys={[sheets]}>
              {sheets.map((cells, i) => (
                <LabelSheet key={i} cells={cells} preset={preset} options={options} />
              ))}
            </PanelBoundary>
          </div>,
          document.body,
        )}
    </ErpPage>
  );
}
