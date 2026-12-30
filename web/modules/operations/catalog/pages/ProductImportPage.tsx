import Papa from 'papaparse';
import { useMemo, useRef, useState, type ChangeEvent } from 'react';
import { DownloadIcon, FileSpreadsheetIcon, PlayIcon, UploadIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { readCsvFile } from '@erp/kit/csvBytes';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ProductImportResults } from './ProductImportResults';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import {
  autoMapProductHeaders,
  buildProductImportItems,
  duplicateImportTargets,
  locationStockColumnOf,
  parseCsvTable,
  parseXlsxTable,
  PRODUCT_TEMPLATE_CSV,
  productImportFields,
  productTemplateCsv,
  unreadableCells,
  type ProductImportFieldKey,
  type ProductImportItemPayload,
  type ProductImportResult,
} from '../lib/productImport';
import { IMPORT_BATCH, IMPORT_TIMEOUT_MS, runProductImport } from '../lib/productImportRun';

function downloadTemplate(csv: string) {
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'linear-erp-products-template.csv';
  a.click();
  URL.revokeObjectURL(url);
}

/**
 * `/erp/catalog/import`: bulk CSV & Excel (.xlsx) product uploader with
 * interactive column mapping, dry-run validation preview, SKU upsert,
 * category auto-creation, and per-location opening stock.
 */
export default function ProductImportPage() {
  const toast = useToast();
  const shown = useCustomFields('Product');
  const own = useMemo(() => shown.filter((field) => !field.readOnly), [shown]);
  const fileRef = useRef<HTMLInputElement>(null);
  const [sourceName, setSourceName] = useState('');
  const [csvText, setCsvText] = useState('');
  const [headers, setHeaders] = useState<readonly string[]>([]);
  const [rows, setRows] = useState<readonly (readonly string[])[]>([]);
  const [mapping, setMapping] = useState<ProductImportFieldKey[]>([]);
  const [mode, setMode] = useState<'upsert' | 'create_only'>('upsert');
  const [defaultWarehouseId, setDefaultWarehouseId] = useState('');
  const [busy, setBusy] = useState(false);
  const [reading, setReading] = useState(false);
  const [parseError, setParseError] = useState('');
  const [result, setResult] = useState<ProductImportResult | null>(null);
  const [done, setDone] = useState(0);
  /** The keys of requests no answer came back for: sent again, they must not run twice. */
  const unanswered = useRef(new Map<string, string>());

  const warehouses = useErpResource('entity:Warehouse:product-import', (signal) =>
    listEntities('Warehouse', { size: 100, sort: 'name', fields: ['id', 'name', 'code'], signal }),
  );
  const warehouseList = warehouses.data?.items ?? [];

  const applyTable = (
    nextHeaders: readonly string[],
    nextRows: readonly (readonly string[])[],
    label: string,
  ) => {
    setHeaders(nextHeaders);
    setRows(nextRows);
    if (nextHeaders.join('\n') !== headers.join('\n')) {
      setMapping(autoMapProductHeaders(nextHeaders, own));
    }
    setSourceName(label);
    setParseError('');
    setResult(null);
  };

  const rejectFile = (err: unknown) => {
    applyTable([], [], '');
    setParseError(err instanceof Error ? err.message : 'Could not parse file.');
  };

  const handleFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setReading(true);
    setCsvText('');
    try {
      if (/\.xlsx$/i.test(file.name)) {
        const buf = await file.arrayBuffer();
        const parsed = await parseXlsxTable(buf);
        applyTable(parsed.headers, parsed.rows, file.name);
      } else {
        const text = await readCsvFile(file);
        setCsvText(text);
        const parsed = parseCsvTable(text);
        applyTable(parsed.headers, parsed.rows, file.name);
      }
      toast.push(`Loaded ${file.name}`, 'success');
    } catch (err) {
      rejectFile(err);
    } finally {
      setReading(false);
      e.target.value = '';
    }
  };

  const handlePasteChange = (nextText: string) => {
    setCsvText(nextText);
    try {
      const parsed = parseCsvTable(nextText);
      applyTable(parsed.headers, parsed.rows, nextText.trim() ? 'Pasted CSV' : '');
    } catch (err) {
      rejectFile(err);
    }
  };

  const items = useMemo(
    () => (headers.length > 0 ? buildProductImportItems(headers, rows, mapping, own) : []),
    [headers, rows, mapping, own],
  );
  const hasNameColumn = mapping.includes('name');
  const duplicates = useMemo(() => duplicateImportTargets(headers, mapping), [headers, mapping]);
  const unreadable = useMemo(
    () => unreadableCells(headers, rows, mapping, own),
    [headers, rows, mapping, own],
  );
  const locked = busy || reading;
  const blocked =
    locked ||
    !hasNameColumn ||
    items.length === 0 ||
    unreadable.length > 0 ||
    duplicates.length > 0;

  const send = async (dryRun: boolean, products: readonly ProductImportItemPayload[]) => {
    const payload = {
      mode,
      dry_run: dryRun,
      ...(defaultWarehouseId ? { default_warehouse_id: defaultWarehouseId } : {}),
      products,
    };
    const body = JSON.stringify(payload);
    const idempotencyKey = unanswered.current.get(body) ?? crypto.randomUUID();
    unanswered.current.set(body, idempotencyKey);
    try {
      const res = await callErpFunction<ProductImportResult>('importProducts', payload, undefined, {
        idempotencyKey,
        timeoutMs: IMPORT_TIMEOUT_MS,
      });
      unanswered.current.delete(body);
      return res;
    } catch (err) {
      const answered =
        err instanceof ErpApiError && err.status >= 400 && err.status < 500 && err.status !== 409;
      if (answered) unanswered.current.delete(body);
      throw err;
    }
  };

  const runImport = async (dryRun: boolean) => {
    if (blocked) return;
    setResult(null);
    setBusy(true);
    const { result: res, error } = await runProductImport(
      items,
      (batch) => send(dryRun, batch),
      setDone,
      { dryRun },
    );
    setBusy(false);
    if (error) {
      toast.push(error instanceof Error ? error.message : 'Product import failed.', 'error');
      if (dryRun || res.rows.length === 0) return;
    }
    setResult(res);
    if (dryRun) {
      toast.push(
        `Preview ready: ${res.created} create, ${res.updated} update, ${res.failed} error(s).`,
        res.failed > 0 ? 'info' : 'success',
      );
      return;
    }
    invalidateErpResources(
      'entity:Product',
      'entity:Category',
      'entity:StockLevel',
      'entity:StockAdjustment',
    );
    toast.push(
      `Imported ${res.created + res.updated} products (${res.created} created, ${res.updated} updated).`,
      res.failed > 0 || error ? 'info' : 'success',
    );
    const saved = new Set(
      res.rows.filter((r) => r.action !== 'error' && !r.error).map((r) => r.row),
    );
    const left = rows.filter((_, index) => !saved.has(index + 1));
    setRows(left);
    setCsvText(left.length > 0 ? Papa.unparse([headers, ...left].map((row) => [...row])) : '');
  };

  return (
    <ErpPage
      icon={UploadIcon}
      eyebrow="Catalog"
      title="Import products"
      description="Upload a CSV or Excel (.xlsx) catalog to create or update products, add missing categories, and set opening stock by location."
      actions={
        <>
          <Btn
            size="sm"
            variant="quiet"
            icon={<DownloadIcon className="size-3.5" />}
            onClick={() => downloadTemplate(productTemplateCsv(own))}
          >
            Download CSV template
          </Btn>
          <ButtonLink to={erpModulePath('catalog', '')}>Back to catalog</ButtonLink>
        </>
      }
    >
      <ErpStack>
        <ErpSection
          title="1. Upload file or paste CSV"
          description="Supports .csv and .xlsx files. Add columns such as stock:Downtown and stock:Mall to set opening stock in several locations at once."
          padded
        >
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
              <input
                ref={fileRef}
                type="file"
                disabled={locked}
                accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                className="sr-only"
                aria-label="Upload CSV or Excel file"
                onChange={(e) => void handleFile(e)}
              />
              <Btn
                variant="primary"
                icon={<FileSpreadsheetIcon className="size-3.5" />}
                disabled={locked}
                onClick={() => fileRef.current?.click()}
              >
                Choose CSV or XLSX file
              </Btn>
              <Btn
                variant="quiet"
                disabled={locked}
                onClick={() => handlePasteChange(productTemplateCsv(own))}
              >
                Load sample catalog
              </Btn>
              {sourceName && (
                <span className={cn(chromeText.sm, 'text-ink2')}>
                  Loaded <strong>{sourceName}</strong> ({formatCount(rows.length)} rows)
                </span>
              )}
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <Field label="When a SKU is already in the catalog">
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={mode}
                  disabled={locked}
                  onChange={(e) => {
                    setMode(e.target.value as 'upsert' | 'create_only');
                    setResult(null);
                  }}
                >
                  <option value="upsert">Update that product</option>
                  <option value="create_only">Leave it as it is and skip the row</option>
                </select>
              </Field>
              <Field
                label="Default location for opening stock"
                hint="Used for rows with an opening stock but no location."
              >
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={defaultWarehouseId}
                  disabled={locked}
                  onChange={(e) => {
                    setDefaultWarehouseId(e.target.value);
                    setResult(null);
                  }}
                >
                  <option value="">None (use each row’s location)</option>
                  {warehouseList.map((w) => (
                    <option key={String(w.id)} value={String(w.id)}>
                      {String(w['name'] ?? w['code'] ?? w.id)}
                    </option>
                  ))}
                </select>
              </Field>
            </div>
            {warehouses.error && !warehouses.data && (
              <LoadFailed
                quiet
                what="the locations"
                error={warehouses.error}
                onRetry={warehouses.reload}
              />
            )}

            <Field label="Or paste CSV rows directly">
              <TextArea
                rows={4}
                disabled={locked}
                value={csvText}
                onChange={(e) => handlePasteChange(e.target.value)}
                placeholder={PRODUCT_TEMPLATE_CSV}
                className="font-mono text-xs"
              />
            </Field>
            {parseError && <Notice badgeTone="warning" title={parseError} />}
          </div>
        </ErpSection>

        {headers.length > 0 && (
          <ErpSection
            title="2. Match columns"
            count={rows.length}
            description="Check which product field each column fills, then preview the result before you import."
            padded
          >
            <div className="space-y-4">
              {!hasNameColumn && (
                <Notice
                  badge="Required"
                  badgeTone="warning"
                  title="Choose the product name column"
                  description="Pick which column holds the product name before you preview or import."
                />
              )}
              {duplicates.length > 0 && (
                <Notice
                  badgeTone="warning"
                  title="Two columns target the same field or location"
                  description={`Review ${duplicates.join(', ')}. Each destination must be unique.`}
                />
              )}
              {unreadable.length > 0 && (
                <Notice
                  badge="Fix first"
                  badgeTone="warning"
                  title={`${countOf(unreadable.length, 'cell')} cannot be read`}
                  description={`${unreadable.slice(0, 5).join(' ')}${unreadable.length > 5 ? ` And ${unreadable.length - 5} more.` : ''}`}
                />
              )}
              <ErpGrid min="13rem">
                {headers.map((header, idx) => {
                  const locCol = locationStockColumnOf(header);
                  return (
                    <Field
                      key={`${header}-${idx}`}
                      label={header || `Column ${idx + 1}`}
                      hint={
                        locCol
                          ? `Detected location stock: ${locCol}`
                          : rows[0]?.[idx]
                            ? `Sample: ${rows[0][idx]}`
                            : undefined
                      }
                      dense
                    >
                      <select
                        className={cn(INPUT_CLS, 'erp-select')}
                        aria-label={`Map column ${header || idx + 1}`}
                        value={mapping[idx] ?? ''}
                        disabled={locked}
                        onChange={(e) => {
                          const next = [...mapping];
                          next[idx] = e.target.value as ProductImportFieldKey;
                          setMapping(next);
                          setResult(null);
                        }}
                      >
                        {productImportFields(own).map((opt) => (
                          <option key={opt.key || '__skip'} value={opt.key}>
                            {opt.label}
                          </option>
                        ))}
                      </select>
                    </Field>
                  );
                })}
              </ErpGrid>

              <div className="flex flex-wrap gap-2 pt-2">
                <Btn
                  variant="quiet"
                  disabled={locked}
                  onClick={() => {
                    setMapping(autoMapProductHeaders(headers, own));
                    setResult(null);
                  }}
                >
                  Reset mapping
                </Btn>
                <Btn
                  variant="quiet"
                  icon={<PlayIcon className="size-3.5" />}
                  disabled={blocked}
                  loading={busy}
                  onClick={() => void runImport(true)}
                >
                  Preview import
                </Btn>
                <Btn
                  variant="primary"
                  icon={<UploadIcon className="size-3.5" />}
                  disabled={blocked}
                  loading={busy}
                  onClick={() => void runImport(false)}
                >
                  {busy && items.length > IMPORT_BATCH
                    ? `${formatCount(done)} of ${formatCount(items.length)} done`
                    : `Import ${countOf(items.length, 'product')}`}
                </Btn>
              </div>
            </div>
          </ErpSection>
        )}

        {result && <ProductImportResults result={result} remaining={rows.length} />}
      </ErpStack>
    </ErpPage>
  );
}
