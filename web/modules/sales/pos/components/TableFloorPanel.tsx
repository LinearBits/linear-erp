import { useState } from 'react';
import { UtensilsCrossedIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpBootstrap } from '@erp/hooks/useErpSession';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { Sheet } from '@erp/components/Sheet';
import type { ParkedTable } from '../lib/parked';
import { listTableChecks } from '../lib/posHospitalityApi';

export type SelectedTable = ParkedTable;

/** Table floor selector loading `TableLayout` records and live KDS ticket counts per table. */
export function TableFloorPanel({
  selected,
  onSelect,
  onClear,
  onClose,
}: {
  readonly selected: SelectedTable | null;
  readonly onSelect: (table: SelectedTable) => void;
  readonly onClear: () => void;
  readonly onClose: () => void;
}) {
  const bootstrap = useErpBootstrap();
  const canLoadFloor = !bootstrap.data || bootstrap.data.enabledModules.has('reservations');
  const [customLabel, setCustomLabel] = useState(selected?.label ?? '');
  const [guestCount, setGuestCount] = useState(String(selected?.guestCount ?? 2));

  const floor = useErpResource(
    `pos:hospitality-floor:${canLoadFloor ? 'tables' : 'checks'}`,
    async (signal) => {
      const [tablesRes, checksRes] = await Promise.allSettled([
        canLoadFloor
          ? listEntities('TableLayout', { size: 100, sort: 'name', signal })
          : Promise.resolve({ items: [], total: 0 }),
        listTableChecks(signal),
      ]);
      return {
        tables: tablesRes.status === 'fulfilled' ? tablesRes.value.items : [],
        checks: checksRes.status === 'fulfilled' ? checksRes.value : [],
      };
    },
  );

  const checksById = new Map(
    (floor.data?.checks ?? []).filter((c) => c.table_layout_id).map((c) => [c.table_layout_id, c]),
  );
  const checksByLabel = new Map(
    (floor.data?.checks ?? [])
      .filter((c) => c.table_label)
      .map((c) => [c.table_label.toLowerCase(), c]),
  );
  const guests = Math.max(1, Math.floor(Number(guestCount) || 1));

  return (
    <Sheet
      open
      onClose={onClose}
      title="Select table"
      subtitle="Assign this order to a dining table or tab."
      footer={
        <>
          {selected && (
            <Btn
              variant="quiet"
              className="me-auto"
              onClick={() => {
                onClear();
                onClose();
              }}
            >
              Clear table (takeaway)
            </Btn>
          )}
          <Btn variant="quiet" onClick={onClose}>
            Cancel
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field label="Guests">
          <TextInput
            inputMode="numeric"
            value={guestCount}
            onChange={(e) => setGuestCount(e.target.value)}
            className="w-28"
          />
        </Field>
        {floor.loading && !floor.data ? (
          <Skeleton className="h-36 w-full" ariaLabel="Loading floor plan" />
        ) : (
          (floor.data?.tables ?? []).length > 0 && (
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              {(floor.data?.tables ?? []).map((tbl) => {
                const id = String(tbl.id ?? '');
                const label = pickRecordLabel(tbl) || 'Table';
                const check = checksById.get(id) ?? checksByLabel.get(label.toLowerCase());
                const isSelected = selected?.id === id || selected?.label === label;
                const cap = Number(tbl['seat_capacity']) || 0;
                return (
                  <button
                    tabIndex={0}
                    key={id || label}
                    type="button"
                    aria-pressed={isSelected}
                    onClick={() => {
                      onSelect({ id: id || undefined, label, guestCount: guests });
                      onClose();
                    }}
                    className={cn(
                      'flex flex-col items-start gap-1 rounded-lg border p-2.5 text-start transition-colors',
                      isSelected
                        ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)]'
                        : 'border-edge bg-panel hover:bg-panel2',
                    )}
                  >
                    <span className="flex w-full items-center justify-between gap-1">
                      <span className={cn(chromeText.sm, 'font-semibold text-ink')}>{label}</span>
                      <UtensilsCrossedIcon aria-hidden="true" className="size-3.5 text-ink3" />
                    </span>
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      {cap > 0 ? `${cap} seats` : 'Table'}
                    </span>
                    {check && (
                      <Chip tone="warn">{`${check.ticket_count} fired · ${check.item_count} items`}</Chip>
                    )}
                  </button>
                );
              })}
            </div>
          )
        )}
        <form
          className="flex items-end gap-2 border-t border-edge pt-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (!customLabel.trim()) return;
            onSelect({ label: customLabel.trim(), guestCount: guests });
            onClose();
          }}
        >
          <div className="min-w-0 flex-1">
            <Field label="Custom table / bar tab">
              <TextInput
                value={customLabel}
                placeholder="e.g. Patio 4 or Bar Tab #2"
                onChange={(e) => setCustomLabel(e.target.value)}
              />
            </Field>
          </div>
          <Btn type="submit" variant="primary" disabled={!customLabel.trim()}>
            Assign
          </Btn>
        </form>
      </div>
    </Sheet>
  );
}
