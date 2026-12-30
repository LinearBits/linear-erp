import { useEffect, useMemo, useRef, useState, type ChangeEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { BarcodeIcon, CheckCircle2Icon, ShieldCheckIcon, TagIcon, UploadIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  Notice,
  Skeleton,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { readCsvFile } from '@erp/kit/csvBytes';
import { countOf, formatCount, formatList } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { rescueFocus } from '@erp/components/focusRescue';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpGrid, ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { UpdatedAt } from '@erp/components/RefreshButton';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { labelCode } from '../lib/labels';
import {
  attributeColumnsOf,
  barcodesOf,
  describeBarcodeHit,
  importToast,
  parseVariantCsv,
  rowsNameTheirProduct,
  skippedVariantCsv,
  textOf,
  variantImportPayload,
  type BarcodeHit,
  type VariantImportResult,
} from '../lib/variantImport';
import { IMPORT_TIMEOUT_MS } from '../lib/productImportRun';
import { Barcode } from '../components/Barcode';
import { isPlainClick } from '../components/links';
import { VariantImportPreview } from './VariantImportPreview';

interface BarcodeValidationResult {
  readonly valid?: boolean;
  readonly duplicates?: readonly BarcodeHit[];
  readonly conflicts?: readonly BarcodeHit[];
}

const SAMPLE_CSV =
  'name,sku,barcode,price,cost_price\nSmall / Black,TEE-S-BLK,88001001,29.00,12.00\nMedium / Black,TEE-M-BLK,88001002,29.00,12.00';

function LatestVariants() {
  const variants = useErpResource('entity:ProductVariant:barcodes', (signal) =>
    listEntities('ProductVariant', {
      page: 1,
      size: 12,
      sort: '-created_at',
      fields: ['id', 'name', 'sku', 'barcode'],
      signal,
    }),
  );
  const rows = variants.data?.items ?? [];
  return (
    <ErpSection
      title="Latest variants"
      count={variants.data ? rows.length : undefined}
      description="Newest first, with the barcode a scanner reads"
      padded
      actions={<UpdatedAt at={variants.updatedAt} />}
    >
      {variants.error ? (
        <LoadFailed
          bare
          title="Could not load the latest variants."
          error={variants.error}
          onRetry={variants.reload}
        />
      ) : !variants.data ? (
        <Skeleton className="h-32" ariaLabel="Loading the latest variants" />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={<BarcodeIcon />}
          title="No variants yet"
          hint="Imported variants show here with their barcodes."
        />
      ) : (
        <ErpGrid as="ul" min="8.5rem" label="Latest variants">
          {rows.map((v) => {
            const code = labelCode({ barcode: textOf(v['barcode']), sku: textOf(v['sku']) });
            return (
              <li
                key={String(v.id)}
                className="min-w-0 rounded-[var(--radius)] border border-edge bg-white p-2 text-center text-black"
              >
                <div className="truncate text-xs font-medium">{textOf(v['name'])}</div>
                {code && <Barcode value={code} className="mt-1 block h-8 w-full" />}
                <div className="mt-0.5 truncate font-mono text-[12px]">{code || '—'}</div>
              </li>
            );
          })}
        </ErpGrid>
      )}
    </ErpSection>
  );
}

/**
 * `/erp/catalog/variant-import`: variants pasted as CSV, their barcodes
 * checked for uniqueness (`validateBarcodesUnique`) and imported in one
 * transaction (`importVariantsFromCsv`), beside the latest variants' barcodes.
 */
export default function VariantImportPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const [productId, setProductId] = useState('');
  const [csv, setCsv] = useState('');
  const [imported, setImported] = useState({ csv: '', productId: '' });
  const importing = useRef(false);
  const [busy, setBusy] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const [reading, setReading] = useState(false);
  const [checkingBarcodes, setCheckingBarcodes] = useState(false);
  const [conflicts, setConflicts] = useState<readonly string[] | null>(null);
  const [lastResult, setLastResult] = useState<VariantImportResult | null>(null);

  const resultRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (lastResult) rescueFocus(resultRef);
  }, [lastResult]);

  const { rows: parsedRows, error } = useMemo(() => {
    try {
      return { rows: parseVariantCsv(csv), error: '' };
    } catch (err) {
      return { rows: [], error: err instanceof Error ? err.message : 'Invalid CSV.' };
    }
  }, [csv]);
  const needsParent = parsedRows.length > 0 && !productId && !rowsNameTheirProduct(parsedRows);
  const attributeColumns = attributeColumnsOf(parsedRows);
  const dirty = csv !== imported.csv || productId !== imported.productId;
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The CSV and parent product you entered are not kept.',
  });
  const labelsPath = `${erpModulePath('catalog', 'labels')}${productId ? `?ids=${encodeURIComponent(productId)}` : ''}`;
  const locked = busy || checkingBarcodes || reading;
  const updateCsv = (next: string) => {
    setCsv(next);
    setConflicts(null);
    setLastResult(null);
  };
  const upload = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    event.target.value = '';
    setReading(true);
    try {
      updateCsv(await readCsvFile(file));
    } catch {
      toast.push('Could not read this file. Choose a CSV file or paste the rows.', 'error');
    } finally {
      setReading(false);
    }
  };

  const handleValidateBarcodes = async () => {
    const codes = barcodesOf(parsedRows);
    if (codes.length === 0) {
      toast.push('No barcodes in the CSV to validate.', 'info');
      return;
    }
    setCheckingBarcodes(true);
    try {
      const res = await callErpFunction<BarcodeValidationResult>('validateBarcodesUnique', {
        codes,
      });
      const found = (res.duplicates ?? res.conflicts ?? []).map(describeBarcodeHit);
      if (res.valid === false && found.length === 0) {
        toast.push('Barcode validation failed. Check the codes and try again.', 'error');
        return;
      }
      setConflicts(found);
      if (found.length === 0) {
        toast.push(
          codes.length === 1
            ? 'The barcode is unique.'
            : `All ${formatCount(codes.length)} barcodes are unique.`,
          'success',
        );
      } else {
        toast.push(`Found ${countOf(found.length, 'duplicate barcode')}.`, 'error');
      }
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Barcode validation failed.', 'error');
    } finally {
      setCheckingBarcodes(false);
    }
  };

  const handleImport = async () => {
    if (
      importing.current ||
      locked ||
      !dirty ||
      parsedRows.length === 0 ||
      needsParent ||
      conflicts?.length
    )
      return;
    importing.current = true;
    setBusy(true);
    setLastResult(null);
    try {
      const res = await callErpFunction<VariantImportResult>(
        'importVariantsFromCsv',
        {
          variants: variantImportPayload(parsedRows, productId),
        },
        undefined,
        { timeoutMs: IMPORT_TIMEOUT_MS },
      );
      setLastResult(res);
      if (res.created === parsedRows.length && importToast(res).tone === 'success') {
        setImported({ csv, productId });
      } else if (res.created && res.skipped_rows?.length) {
        setCsv(skippedVariantCsv(parsedRows, res.skipped_rows));
        setConflicts(null);
      }
      invalidateErpResources('entity:ProductVariant');
      const outcome = importToast(res);
      toast.push(outcome.message, outcome.tone);
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Variant import failed.', 'error');
    } finally {
      importing.current = false;
      setBusy(false);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={UploadIcon}
      eyebrow="Catalog"
      title="Import variants"
      description="Add many product variants from a spreadsheet and print their barcode labels. A row with a problem is skipped and stays in the box for you to fix."
      actions={
        <ButtonLink
          to={labelsPath}
          icon={<TagIcon aria-hidden="true" className="size-3.5" />}
          onClick={(event) => {
            if (!dirty || !isPlainClick(event)) return;
            event.preventDefault();
            guard(() => void navigate(labelsPath));
          }}
        >
          Print labels
        </ButtonLink>
      }
    >
      {prompt}
      <ErpColumns cols={2}>
        <ErpSection
          title="Import variants"
          padded
          landmark
          bodyClassName="flex flex-col gap-[var(--erp-gap,0.75rem)]"
        >
          <fieldset disabled={locked} className="grid min-w-0 gap-[var(--erp-gap,0.75rem)]">
            <Field
              label="Parent product"
              hint="Used for rows without a product_name or product_id."
              dense
            >
              <RefPicker
                entity="Product"
                value={productId}
                onChange={(id) => {
                  setProductId(id);
                  setConflicts(null);
                  setLastResult(null);
                }}
                name="product_id"
                label="Parent product"
              />
            </Field>
            <div className="flex flex-wrap gap-2">
              <input
                ref={fileInput}
                type="file"
                accept=".csv,text/csv"
                aria-label="Upload variant CSV"
                className="sr-only"
                onChange={(event) => void upload(event)}
              />
              <Btn variant="quiet" loading={reading} onClick={() => fileInput.current?.click()}>
                Choose CSV file
              </Btn>
              <ReportCsvButton
                title="Variant template"
                label="Download template"
                fileName="linear-erp-variants-template.csv"
                csvOnly
                header={[
                  'name',
                  'sku',
                  'barcode',
                  'price',
                  'cost_price',
                  'scale_number',
                  'Size',
                  'Color',
                ]}
                rows={() => [
                  ['Small / Black', 'TEE-S-BLK', '88001001', 29, 12, '', 'Small', 'Black'],
                ]}
              />
            </div>
            <Field
              label="Variants CSV"
              hint="Columns: name, sku, barcode, price, cost_price, scale_number. Any other column, such as Size or Color, is saved as an attribute of the variant. A blank price or cost_price uses the product's. Add product_name or product_id to import for several products."
              dense
            >
              <TextArea
                rows={7}
                spellCheck={false}
                autoComplete="off"
                placeholder={SAMPLE_CSV}
                value={csv}
                onChange={(e) => updateCsv(e.target.value)}
                className="font-mono text-xs"
              />
            </Field>
          </fieldset>
          {error && <Notice badge="CSV" badgeTone="warning" title={error} />}
          {attributeColumns.length > 0 && (
            <Notice
              badge="Attributes"
              badgeTone="default"
              title={`Saved as attributes of each variant: ${formatList(attributeColumns)}`}
            />
          )}
          {needsParent && (
            <Notice badge="Step 1" badgeTone="default" title="Select a parent product first" />
          )}
          {conflicts && (
            <Notice
              badge={conflicts.length === 0 ? 'Unique' : 'Conflicts'}
              badgeTone={conflicts.length === 0 ? 'success' : 'warning'}
              title={
                conflicts.length === 0
                  ? 'All barcodes in this CSV are unique.'
                  : `Duplicate barcodes: ${formatList(conflicts)}`
              }
            />
          )}
          {lastResult && (
            <div
              ref={resultRef}
              role="status"
              tabIndex={-1}
              className="flex flex-wrap items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2 outline-none"
            >
              <CheckCircle2Icon aria-hidden="true" className="size-4 text-good" />
              <Chip
                tone="good"
                icon={null}
              >{`${formatCount(lastResult.created ?? 0)} created`}</Chip>
              {(lastResult.skipped ?? 0) > 0 && (
                <Chip tone="warn" icon={null}>
                  {`${formatCount(lastResult.skipped ?? 0)} skipped`}
                </Chip>
              )}
              {Boolean(lastResult.created && lastResult.skipped_rows?.length) && (
                <p className={cn(chromeText.xs, 'w-full')}>
                  Only the skipped rows remain in the CSV for correction.
                </p>
              )}
              {lastResult.errors && lastResult.errors.length > 0 && (
                <p className={cn(chromeText.xs, 'w-full text-bad')}>
                  {lastResult.errors.slice(0, 3).join(' · ')}
                </p>
              )}
              {lastResult.not_found_products && lastResult.not_found_products.length > 0 && (
                <p className={cn(chromeText.xs, 'w-full text-bad')}>
                  {`No product named ${formatList(lastResult.not_found_products.slice(0, 3), 'or')}`}
                </p>
              )}
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            <Btn
              variant="quiet"
              loading={checkingBarcodes}
              disabled={locked || parsedRows.length === 0}
              icon={<ShieldCheckIcon className="size-3.5" />}
              onClick={() => void handleValidateBarcodes()}
            >
              {checkingBarcodes ? 'Validating…' : 'Validate barcodes'}
            </Btn>
            <Btn
              variant="primary"
              loading={busy}
              disabled={
                locked ||
                !dirty ||
                parsedRows.length === 0 ||
                needsParent ||
                Boolean(conflicts?.length)
              }
              icon={<UploadIcon className="size-3.5" />}
              onClick={() => void handleImport()}
            >
              {busy ? 'Importing…' : `Import ${countOf(parsedRows.length, 'variant')}`}
            </Btn>
          </div>
        </ErpSection>

        <div className="min-w-0 space-y-4">
          {parsedRows.length > 0 && (
            <VariantImportPreview rows={parsedRows} productId={productId} />
          )}
          <LatestVariants />
        </div>
      </ErpColumns>
    </ErpPage>
  );
}
