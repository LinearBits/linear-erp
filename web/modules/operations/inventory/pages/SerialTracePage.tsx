import { useState, type FormEvent } from 'react';
import { FingerprintIcon } from 'lucide-react';
import { Btn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatDateTime } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { TextLink } from '../components/links';
import { SerialPickList, Trace } from './SerialTraceParts';

const SERIAL_FIELDS = [
  'id',
  'serial',
  'product_id',
  'product_variant_id',
  'status',
  'warehouse_id',
  'batch_id',
  'purchase_order_id',
  'sale_id',
  'invoice_id',
  'warranty_start',
  'warranty_end',
  'notes',
  'created_at',
  'updated_at',
];
/**
 * `/erp/inventory/serial-trace?serial=`: look a unit up by its serial number
 * (typed or scanned) and follow it: product, where it is, the order that
 * brought it, the sale or invoice that took it, its warranty, and every stock movement
 * that carried it.
 */
export default function SerialTracePage() {
  const [query, setQuery] = useQueryParam('serial', '');
  const [chosenId, setChosenId] = useQueryParam('id', '');
  const [text, setText] = useState(query);
  const [shownQuery, setShownQuery] = useState(query);
  if (shownQuery !== query) {
    setShownQuery(query);
    setText(query);
  }

  const found = useErpResource(query ? `entity:SerialNumber:trace:${query}` : null, (signal) =>
    listEntities('SerialNumber', {
      size: 20,
      filter: { serial: query },
      fields: SERIAL_FIELDS,
      signal,
    }),
  );
  const recent = useErpResource(query ? null : 'entity:SerialNumber:trace-recent', (signal) =>
    listEntities('SerialNumber', {
      size: 8,
      sort: '-created_at',
      fields: ['id', 'serial', 'status', 'created_at'],
      signal,
    }),
  );
  const matches = found.data?.items ?? [];
  const serial =
    matches.find((m) => String(m.id) === chosenId) ??
    (matches.length === 1 ? matches[0] : undefined);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    trace(text.trim());
  };
  const trace = (serial: string) => {
    setQuery(serial || null, { push: true });
    setChosenId(null, { push: true });
  };

  return (
    <ErpPage
      size="default"
      icon={FingerprintIcon}
      eyebrow="Inventory"
      title="Trace a serial number"
      description="Find one unit by its serial number and see where it came from, where it is, and where it went."
    >
      <ErpStack>
        <form onSubmit={submit} className="max-w-xl" role="search">
          <ErpToolbar
            label="Find a serial number"
            start={
              <SearchField
                value={text}
                onChange={setText}
                label="Serial number"
                placeholder="Type or scan a serial number"
                className="flex-1 font-mono"
                slashFocus
              />
            }
            end={
              <Btn variant="primary" type="submit" disabled={!text.trim()}>
                Trace
              </Btn>
            }
          />
        </form>

        {!query ? (
          <ErpSection title="Recently recorded" count={recent.data?.items.length || undefined}>
            {recent.error && !recent.data ? (
              <LoadFailed
                title="Could not load serial numbers"
                error={recent.error}
                onRetry={recent.reload}
                bare
              />
            ) : !recent.data ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                <Skeleton className="h-20" />
              </div>
            ) : recent.data.items.length === 0 ? (
              <EmptyState
                icon={<FingerprintIcon />}
                title="No serial numbers yet"
                hint="Products that track serials record them when goods are received."
              />
            ) : (
              <SerialPickList
                label="Recently recorded serial numbers"
                rows={recent.data.items}
                mono
                primary={(s) => str(s['serial'])}
                onPick={(s) => trace(str(s['serial']))}
              />
            )}
          </ErpSection>
        ) : found.error && !found.data ? (
          <LoadFailed
            title="Could not look the serial up"
            error={found.error}
            onRetry={found.reload}
          />
        ) : !found.data ? (
          <Skeleton className="h-40" ariaLabel="Looking the serial up" />
        ) : matches.length === 0 ? (
          <EmptyState
            icon={<FingerprintIcon />}
            title={`No unit has the serial ${query}`}
            hint="Serial numbers match exactly; check the characters, or find it in the serial numbers list."
            action={
              <span className="flex flex-wrap items-center justify-center gap-3">
                <TextLink
                  to={`${erpModulePath('inventory', 'serials')}?q=${encodeURIComponent(query)}`}
                  size="sm"
                >
                  Search the list
                </TextLink>
                <Btn variant="quiet" onClick={() => trace('')}>
                  Clear the search
                </Btn>
              </span>
            }
          />
        ) : !serial ? (
          <ErpSection
            id="shared-serial"
            title={`${countOf(matches.length, 'unit')} share this serial`}
            description="Pick the unit to trace"
          >
            <SerialPickList
              label="Units with this serial"
              rows={matches}
              primary={(m) => `Received ${formatDateTime(str(m['created_at']))}`}
              onPick={(m) => setChosenId(String(m.id), { push: true })}
            />
          </ErpSection>
        ) : (
          <Trace key={String(serial.id)} serial={serial} />
        )}
      </ErpStack>
    </ErpPage>
  );
}
