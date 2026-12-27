import {
  useDeferredValue,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from 'react';
import { useNavigate } from 'react-router-dom';
import { CalculatorIcon, PencilIcon, TagsIcon } from 'lucide-react';
import { announce, Btn, EmptyState, Field, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { pickRecordLabel } from '@erp/kit/entity';
import { countOf, formatMoney, showingOf } from '@erp/kit/format';
import { getEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { firstControl, useFocusRescue } from '@erp/components/focusRescue';
import { ErpPage } from '@erp/components/ErpPage';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { num, text } from '../lib/documents';
import { errorText, mediumDay } from '../lib/format';
import {
  draftItems,
  itemsPayload,
  itemsSave,
  matchingItems,
  nextKey,
  sameItems,
  type ItemDraft,
  type ItemsError,
} from '../lib/priceListItems';
import { FootNote, HeaderNote } from '../components/layout';
import { OpenRecordPage } from '../components/OpenRecordPage';
import { PriceListItemRow } from '../components/PriceListItemRow';
import { PriceSimulatorSheet } from '../components/PriceSimulatorSheet';
import { useCatalogProducts } from '../components/useCatalogProducts';

/**
 * `/erp/sales/price-list?id=…`: one price list's products (linear-erp
 * `PriceListItemsEditorContent`): each product's list price, a minimum
 * quantity, and quantity breaks, next to its catalog price.
 */
export default function PriceListItemsPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  if (!id) {
    return (
      <OpenRecordPage
        icon={TagsIcon}
        title="Price list products"
        description="Open a price list to set its product prices and quantity breaks."
        entity="PriceList"
        noun="Price list"
        name="price_list"
        pathFor={(picked) =>
          `${erpModulePath('sales', 'price-list')}?id=${encodeURIComponent(picked)}`
        }
      />
    );
  }
  return <Editor key={id} id={id} />;
}

function Editor({ id }: { readonly id: string }) {
  const can = useErpCan();
  const toast = useToast();
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const list = useErpResource(`entity:PriceList:items:${id}`, (signal) =>
    getEntity('PriceList', id, signal),
  );
  const record = list.data;
  // The rows of the last save stand in for the stored ones until the read after it lands.
  const [saved, setSaved] = useState<{
    readonly over: unknown;
    readonly rows: readonly ItemDraft[];
    readonly updatedAt: string | undefined;
  } | null>(null);
  const held = saved !== null && saved.over === record ? saved : null;
  const stored = useMemo(() => held?.rows ?? (record ? draftItems(record) : []), [held, record]);
  const [rows, setRows] = useState<readonly ItemDraft[] | null>(null);
  const current = rows ?? stored;
  const dirty = useMemo(() => rows !== null && !sameItems(rows, stored), [rows, stored]);
  const [query, setQuery] = useQueryText('q');
  const [error, setError] = useState<ItemsError | null>(null);
  const [saving, setSaving] = useState(false);
  const [picker, setPicker] = useState(0);
  const [simOpen, setSimOpen] = useState(false);
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const formId = useId();
  const errorId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const addRef = useRef<HTMLDivElement>(null);
  const focusItem = useRef<string | null>(null);
  const armRescue = useFocusRescue(formRef, {
    rows: '[data-item]',
    control: 'input',
    fallback: () => (addRef.current ? firstControl(addRef.current) : null),
  });
  const backToList = () => {
    if (formRef.current?.contains(document.activeElement)) return;
    armRescue(() => (formRef.current ? firstControl(formRef.current) : null));
  };
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The prices, quantities, and products you changed have not been saved.',
  });
  const mayEdit = can('price_lists:update');
  const code = (record && text(record['currency'])) || currency;
  const money = (value: number) => formatMoney(value, code);

  const catalog = useCatalogProducts(current);
  const typed = query.trim().toLowerCase();
  const deferredNeedle = useDeferredValue(typed);
  const needle = typed ? deferredNeedle : '';
  const shown = useMemo(() => matchingItems(current, catalog, needle), [current, catalog, needle]);

  useEffect(() => {
    if (error && error.row >= 0) focusFirstInvalid(formRef.current);
  }, [error]);
  useEffect(() => {
    const key = focusItem.current;
    if (key === null) return;
    focusItem.current = null;
    formRef.current?.querySelector<HTMLElement>(`[data-item="${key}"] input`)?.focus();
  }, [current]);

  if (!record) {
    return (
      <ErpPage size="default" icon={TagsIcon} eyebrow="Price list" title="Price list">
        {list.error ? (
          <RecordLoadFailed
            noun="price list"
            record={list}
            back={{ to: erpModulePath('sales', 'price-lists'), label: 'All price lists' }}
          />
        ) : (
          <Skeleton className="h-80 w-full" />
        )}
      </ErpPage>
    );
  }

  const edit = (key: string, patch: Partial<ItemDraft>) => {
    setRows(current.map((row) => (row.key === key ? { ...row, ...patch } : row)));
    setError(null);
  };
  const nameOf = (row: ItemDraft) => catalog?.get(row.productId)?.name || row.productName;
  const remove = (key: string) => {
    const removed = current.find((row) => row.key === key);
    setRows(current.filter((row) => row.key !== key));
    setError(null);
    if (removed) announce(`${nameOf(removed) || 'Product'} removed`);
  };
  const add = async (productId: string) => {
    setPicker((n) => n + 1);
    if (!productId) return;
    if (current.some((row) => row.productId === productId)) {
      toast.push('That product is already on the list', 'error');
      return;
    }
    let product: Awaited<ReturnType<typeof getEntity>>;
    try {
      product = await getEntity('Product', productId);
    } catch (err) {
      toast.push(errorText(err, 'Could not read that product. Choose it again.'), 'error');
      return;
    }
    const key = nextKey('i');
    focusItem.current = key;
    setRows((prev) => {
      const now = prev ?? stored;
      // Chosen twice before the first answer: one row is enough.
      if (now.some((row) => row.productId === productId)) return now;
      return [
        ...now,
        {
          key,
          productId,
          productName: pickRecordLabel(product),
          sku: text(product['sku']),
          price: num(product['price']) > 0 ? String(num(product['price'])) : '',
          minQty: '',
          tiers: [],
        },
      ];
    });
    setError(null);
    announce(`${pickRecordLabel(product)} added`);
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!mayEdit || !dirty || saving) return;
    const result = itemsPayload(current);
    if (!result.ok) {
      setError({ error: result.error, row: result.row, field: result.field, tier: result.tier });
      return;
    }
    const sent = rows;
    setSaving(true);
    try {
      const storedAt = typeof record['updated_at'] === 'string' ? record['updated_at'] : undefined;
      const after = await updateEntity(
        'PriceList',
        id,
        itemsSave(record, result.items),
        held ? held.updatedAt : storedAt,
      );
      const savedAt = after['updated_at'];
      toast.push('Price list saved', 'success');
      backToList();
      setSaved({
        over: record,
        rows: current,
        updatedAt: typeof savedAt === 'string' ? savedAt : undefined,
      });
      // Edits typed while the save was on its way stay, still unsaved.
      setRows((latest) => (latest === sent ? null : latest));
      invalidateErpResources('entity:PriceList:');
    } catch (err) {
      setError({ error: errorText(err, 'The list was not saved.'), row: -1, field: 'product' });
    } finally {
      setSaving(false);
    }
  };

  const approval = text(record['approval_status']).toLowerCase();
  const detailsPath = `${erpModulePath('sales', 'price-lists')}?record=${encodeURIComponent(id)}`;
  const active =
    record['is_active'] !== false && text(record['status']).toLowerCase() !== 'inactive';
  const validity = [mediumDay(record['effective_from']), mediumDay(record['effective_to'])];

  return (
    <ErpPage
      icon={TagsIcon}
      eyebrow="Price list"
      title={text(record['name']) || 'Price list'}
      description={[
        code,
        validity[0] || validity[1]
          ? `${validity[0] || 'Any time'} – ${validity[1] || 'open-ended'}`
          : 'Always valid',
        countOf(current.length, 'product'),
      ]
        .filter(Boolean)
        .join(' · ')}
      actions={
        <>
          <Btn
            size="sm"
            variant="quiet"
            icon={<CalculatorIcon className="size-3.5" />}
            onClick={() => setSimOpen(true)}
          >
            Simulate price
          </Btn>
          <StatusChip
            option={
              approval === 'draft'
                ? { value: 'draft', label: 'Draft: not used at checkout', tone: 'warn' }
                : active
                  ? { value: 'active', label: 'Approved and active', tone: 'good' }
                  : { value: 'inactive', label: 'Switched off', tone: 'neutral' }
            }
          />
          {mayEdit && (
            <ButtonLink
              to={detailsPath}
              variant="quiet"
              icon={<PencilIcon className="size-3.5" />}
              onClick={(event) => {
                const newTab =
                  event.button !== 0 ||
                  event.metaKey ||
                  event.ctrlKey ||
                  event.shiftKey ||
                  event.altKey;
                if (!dirty || newTab) return;
                event.preventDefault();
                guard(() => void navigate(detailsPath));
              }}
            >
              Name, dates, and approval
            </ButtonLink>
          )}
          <RefreshButton loading={list.loading} onClick={list.reload} updatedAt={list.updatedAt} />
        </>
      }
    >
      <ErpStack>
        <RecordAutomationBar
          entity="PriceList"
          recordId={id}
          recordLabel={text(record['name'])}
          record={record}
        />
        <ErpToolbar
          label="Price list products"
          sticky
          print="params"
          start={
            <>
              <SearchField
                value={query}
                onChange={setQuery}
                label="Find a product on this list"
                printLabel="Products matching"
                className="w-full max-w-xs"
                slashFocus
              />
              {needle && (
                <HeaderNote>{showingOf(shown.length, current.length, 'product')}</HeaderNote>
              )}
            </>
          }
          end={
            mayEdit ? (
              <>
                {dirty && (
                  <Btn variant="ghost" disabled={saving} onClick={() => setConfirmDiscard(true)}>
                    Discard changes
                  </Btn>
                )}
                <Btn
                  type="submit"
                  form={formId}
                  variant="primary"
                  disabled={!dirty}
                  loading={saving}
                  onClick={(event) => {
                    if (!event.currentTarget.form) void save(event);
                  }}
                >
                  Save prices
                </Btn>
              </>
            ) : undefined
          }
        />
        {error && <ErpFormError id={errorId}>{error.error}</ErpFormError>}

        <ErpSection title="Products and prices" icon={TagsIcon} count={current.length} landmark>
          <form ref={formRef} id={formId} onSubmit={(e) => void save(e)}>
            {current.length === 0 ? (
              <EmptyState
                className="py-8"
                icon={<TagsIcon />}
                title="No products on this list"
                hint="Add a product below; checkout charges its list price to customers on this list."
              />
            ) : shown.length === 0 ? (
              <NoMatches
                query={query}
                onClear={() => setQuery('')}
                clearLabel="Clear search"
                title="No product on this list matches"
                hint={`Nothing here is named “${query.trim()}” or has that SKU.`}
                bare
              />
            ) : (
              <ol aria-label="Products on this list" className="flex flex-col divide-y divide-edge">
                {shown.map(({ row, index }) => (
                  <PriceListItemRow
                    key={row.key}
                    row={row}
                    known={catalog?.get(row.productId)}
                    money={money}
                    mayEdit={mayEdit}
                    invalid={error?.row === index ? error : null}
                    errorId={errorId}
                    onEdit={(patch) => edit(row.key, patch)}
                    onRemove={() => remove(row.key)}
                  />
                ))}
              </ol>
            )}
          </form>
          {mayEdit && (
            <div
              ref={addRef}
              data-print="hide"
              className="border-t border-edge p-[var(--erp-panel-pad,0.75rem)]"
            >
              <Field label="Add a product">
                <RefPicker
                  key={picker}
                  entity="Product"
                  name="add_product"
                  label="Add a product"
                  value=""
                  placeholder="Search products by name or SKU"
                  onChange={(productId) => void add(productId)}
                />
              </Field>
            </div>
          )}
        </ErpSection>
        <FootNote>
          A product’s list price must be above zero; quantity breaks lower it from a whole quantity
          up. Customers get this list through their group or their own price list.
        </FootNote>
      </ErpStack>

      <ConfirmDialog
        open={confirmDiscard}
        title="Discard your changes?"
        body="The prices, quantities, and products you changed since the last save go back to what is stored."
        confirmLabel="Discard changes"
        onConfirm={() => {
          backToList();
          setRows(null);
          setError(null);
          setConfirmDiscard(false);
        }}
        onClose={() => setConfirmDiscard(false)}
      />
      <PriceSimulatorSheet
        open={simOpen}
        onClose={() => setSimOpen(false)}
        priceListId={id}
        money={money}
      />
      {prompt}
    </ErpPage>
  );
}
