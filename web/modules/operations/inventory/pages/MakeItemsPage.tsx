import { useMemo, useState } from 'react';
import { HammerIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Pager } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { TextLink } from '../components/links';
import {
  listMadeItems,
  listMakeableItems,
  MADE_PAGE,
  partKey,
  type MadeItems,
  type MakeableItem,
} from '../lib/makeItems';
import { MadeItemsSheet } from './MadeItemsSheet';
import { MakeItemsSheet } from './MakeItemsSheet';

const quantity = (value: number) => <span className="erp-num">{formatQuantity(value)}</span>;

/**
 * `/erp/inventory/make`: put finished items together from the parts listed on
 * the product (`makeItems`), and undo it (`undoMadeItems`).
 */
export default function MakeItemsPage() {
  const can = useErpCan();
  const canMake = can('stocklevel:edit');
  const currency = useErpCurrency();
  const [warehouseId, setWarehouseId] = useQueryParam('warehouse', '');
  const [text, setText, typed] = useQueryText('q');
  const [page, setPage] = useState(0);
  const [readyOnly, setReadyOnly] = useState(false);
  const [historyQuery, setHistoryQuery] = useState('');
  const [making, setMaking] = useState<MakeableItem | null>(null);
  const [opened, setOpened] = useState<MadeItems | null>(null);

  const makeable = useReviewResource(
    warehouseId ? `entity:StockLevel:makeable:${warehouseId}:${typed}` : null,
    (signal) => listMakeableItems(warehouseId, typed, signal),
  );
  const made = useReviewResource(
    warehouseId ? `entity:StockLevel:made:${warehouseId}:${page}` : null,
    (signal) => listMadeItems(warehouseId, page, signal),
  );
  const reload = () => {
    makeable.reload();
    made.reload();
  };
  const canStart =
    !makeable.loading && !makeable.error && !makeable.lastError && text.trim() === typed.trim();
  const readyItems =
    makeable.data?.items.filter((item) => item.can_make > 0 && !item.problem) ?? [];
  const items = readyOnly ? readyItems : (makeable.data?.items ?? []);
  const historyTerm = historyQuery.trim().toLowerCase();
  const history = (made.data?.items ?? []).filter((item) =>
    [item.number, item.name, item.batch_number, ...item.serial_numbers].some((value) =>
      value.toLowerCase().includes(historyTerm),
    ),
  );
  const selection = made.data?.items.find(
    (item) => item.id === opened?.id && item.warehouse_id === warehouseId,
  );

  const makeableColumns = useMemo(
    (): DataTableColumn<MakeableItem>[] => [
      {
        key: 'name',
        header: 'Item',
        render: (item) => <span className="font-medium text-ink">{item.name}</span>,
      },
      { key: 'on_hand', header: 'In stock', align: 'right', render: (i) => quantity(i.on_hand) },
      { key: 'can_make', header: 'Can make', align: 'right', render: (i) => quantity(i.can_make) },
      {
        key: 'limited_by',
        header: 'Runs out first',
        render: (item) =>
          item.problem ? <span className="text-warn">{item.problem}</span> : item.limited_by || '—',
      },
      ...(canMake
        ? [
            {
              key: 'make',
              header: 'Make',
              headerHidden: true,
              align: 'right' as const,
              render: (item: MakeableItem) => (
                <Btn
                  size="sm"
                  disabled={!canStart || item.can_make <= 0 || Boolean(item.problem)}
                  aria-label={`Make ${item.name}`}
                  onClick={() => setMaking(item)}
                >
                  Make
                </Btn>
              ),
            },
          ]
        : []),
    ],
    [canMake, canStart],
  );
  const madeColumns = useMemo(
    (): DataTableColumn<MadeItems>[] => [
      {
        key: 'number',
        header: 'Number',
        render: (m) => (
          <span className="flex flex-wrap items-center gap-1.5">
            <span className="font-mono text-ink">{m.number}</span>
            {m.status === 'undone' && (
              <Chip tone="warn" icon={null}>
                Undone
              </Chip>
            )}
          </span>
        ),
      },
      { key: 'name', header: 'Item', render: (m) => m.name },
      { key: 'quantity', header: 'Made', align: 'right', render: (m) => quantity(m.quantity) },
      {
        key: 'made_at',
        header: 'When',
        render: (m) => <Timestamp value={m.made_at} show="datetime" />,
      },
      ...(made.data?.items.some((m) => m.total_cost !== undefined)
        ? [
            {
              key: 'total_cost',
              header: 'Cost of the parts',
              align: 'right' as const,
              render: (m: MadeItems) => (
                <span className="erp-num">
                  {m.total_cost === undefined ? '—' : formatMoney(m.total_cost, currency)}
                </span>
              ),
            },
          ]
        : []),
    ],
    [currency, made.data],
  );
  const pages = Math.ceil((made.data?.total ?? 0) / MADE_PAGE);

  return (
    <ErpPage
      size="default"
      icon={HammerIcon}
      eyebrow="Inventory"
      title="Make items"
      description="Put finished items together from their parts. The parts leave stock, and the finished items come in at what the parts cost."
      actions={
        <RefreshButton
          loading={makeable.loading || made.loading}
          onClick={reload}
          updatedAt={[makeable.updatedAt, made.updatedAt]}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Where and what"
          start={
            <>
              <div className="basis-56">
                <RefPicker
                  entity="Warehouse"
                  label="Warehouse"
                  name="warehouse_id"
                  autoSelect="default"
                  value={warehouseId}
                  onChange={(id) => {
                    setWarehouseId(id);
                    setPage(0);
                    setMaking(null);
                    setOpened(null);
                    setHistoryQuery('');
                  }}
                />
              </div>
              <SearchField
                value={text}
                onChange={setText}
                label="Search items to make"
                placeholder="Item name"
                className="flex-1 basis-56 sm:max-w-72"
                slashFocus
              />
            </>
          }
        />
        {!warehouseId ? (
          <p className={cn(chromeText.sm, 'px-1 text-ink3')}>
            Choose the warehouse the parts are in.
          </p>
        ) : (
          <>
            <ErpSection
              title="What you can make"
              count={makeable.data ? items.length : undefined}
              actions={
                <ErpSwitch label="Ready to make only" checked={readyOnly} onChange={setReadyOnly} />
              }
              description={
                makeable.data?.more
                  ? 'The first 200 by name. Search to find the others.'
                  : undefined
              }
              landmark
            >
              {makeable.error && !makeable.data ? (
                <LoadFailed
                  title="Could not load what can be made"
                  error={makeable.error}
                  onRetry={makeable.reload}
                />
              ) : (
                <>
                  {makeable.error && (
                    <InlineLoadFailed
                      quiet
                      what="the latest stock"
                      error={makeable.error}
                      onRetry={makeable.reload}
                      retryLabel="Retry"
                    />
                  )}
                  <DataTable
                    label="Items that can be made"
                    columns={makeableColumns}
                    rows={items}
                    rowKey={partKey}
                    loading={!makeable.data}
                    empty={
                      readyOnly && makeable.data?.items.length
                        ? {
                            icon: <HammerIcon />,
                            title: 'No item is ready to make',
                            hint: 'Review the parts that run out first.',
                            action: (
                              <Btn variant="quiet" onClick={() => setReadyOnly(false)}>
                                Show all items
                              </Btn>
                            ),
                          }
                        : typed
                          ? {
                              icon: <HammerIcon />,
                              title: 'No item to make has this name',
                              hint: 'Check the spelling, or open the product and fill in what it is made of.',
                              action: (
                                <Btn size="sm" variant="quiet" onClick={() => setText('')}>
                                  Clear search
                                </Btn>
                              ),
                            }
                          : {
                              icon: <HammerIcon />,
                              title: 'Nothing to make yet',
                              hint: 'Open a product you keep in stock and list its parts under Made of. It then shows up here.',
                              action: can('product:view') ? (
                                <TextLink to={erpModulePath('catalog', 'products')} size="sm">
                                  Products
                                </TextLink>
                              ) : undefined,
                            }
                    }
                  />
                </>
              )}
            </ErpSection>

            <ErpSection
              title="Made so far"
              count={made.data?.total}
              landmark
              actions={
                <SearchField
                  label="Search this page of production history"
                  placeholder="Number, item, batch or serial"
                  value={historyQuery}
                  onChange={setHistoryQuery}
                />
              }
            >
              {made.error && !made.data ? (
                <LoadFailed
                  title="Could not load what was made"
                  error={made.error}
                  onRetry={made.reload}
                />
              ) : (
                <>
                  {made.error && (
                    <InlineLoadFailed
                      quiet
                      what="the latest list"
                      error={made.error}
                      onRetry={made.reload}
                      retryLabel="Retry"
                    />
                  )}
                  <DataTable
                    label="Items made"
                    columns={madeColumns}
                    rows={history}
                    rowKey={(m) => m.id}
                    loading={!made.data}
                    onRowActivate={setOpened}
                    empty={{
                      icon: <HammerIcon />,
                      title: historyTerm ? 'No match on this page' : 'Nothing made here yet',
                      hint: historyTerm
                        ? 'Try another page or clear the search.'
                        : 'What you make in this warehouse is listed here, and can be undone.',
                      action: historyTerm ? (
                        <Btn variant="quiet" onClick={() => setHistoryQuery('')}>
                          Clear history search
                        </Btn>
                      ) : undefined,
                    }}
                  />
                  {pages > 1 && (
                    <div className="flex justify-end px-3 py-2">
                      <Pager
                        page={page}
                        pageCount={pages}
                        onPageChange={setPage}
                        label="Made items pages"
                      />
                    </div>
                  )}
                </>
              )}
            </ErpSection>
          </>
        )}
      </ErpStack>
      {making && canMake && (
        <MakeItemsSheet
          key={partKey(making)}
          item={making}
          warehouseId={warehouseId}
          currency={currency}
          onClose={() => setMaking(null)}
          onMade={() => {
            setMaking(null);
            setPage(0);
          }}
        />
      )}
      <MadeItemsSheet
        key={opened?.id ?? 'none'}
        made={selection ?? null}
        canUndo={canMake && !made.loading && !made.error && !made.lastError}
        currency={currency}
        onClose={() => setOpened(null)}
      />
    </ErpPage>
  );
}
