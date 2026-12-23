import { ClipboardCheckIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, TextInput } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { COUNT_TYPES, type CountSummary, type CountType } from '../lib/countSheet';

/** The warehouse being counted and the kind of count. */
export function CountSetupPanel({
  warehouse,
  type,
  onWarehouse,
  onType,
}: {
  readonly warehouse: string;
  readonly type: CountType;
  readonly onWarehouse: (id: string) => void;
  readonly onType: (type: CountType) => void;
}) {
  const typeHint = COUNT_TYPES.find((t) => t.value === type)?.hint ?? '';
  return (
    <ErpSection title="What to count" padded collapsible={false}>
      <ErpColumns
        from="md"
        template="minmax(0, 20rem) minmax(0, 1fr)"
        className="gap-[var(--erp-gap,0.5rem)]"
      >
        <Field label="Warehouse">
          <RefPicker
            entity="Warehouse"
            name="warehouse_id"
            label="Warehouse"
            autoSelect="default"
            required
            value={warehouse}
            onChange={onWarehouse}
          />
        </Field>
        <div className="flex flex-col gap-1">
          <span className={cn(chromeText.xs, 'font-medium text-ink2')}>Kind of count</span>
          <Segments label="Kind of count" options={COUNT_TYPES} value={type} onChange={onType} />
          <span className={cn(chromeText.xs, 'text-ink3')}>{typeHint}</span>
        </div>
      </ErpColumns>
    </ErpSection>
  );
}

/** When the count was made, its notes, and the button that records it. */
export function RecordCountPanel({
  type,
  summary,
  countedOn,
  onCountedOn,
  notes,
  onNotes,
  error,
  saving,
  canRecord,
  onRecord,
}: {
  readonly type: CountType;
  readonly summary: CountSummary;
  readonly countedOn: string;
  readonly onCountedOn: (day: string) => void;
  readonly notes: string;
  readonly onNotes: (notes: string) => void;
  readonly error: string | null;
  readonly saving: boolean;
  readonly canRecord: boolean;
  readonly onRecord: () => void;
}) {
  return (
    <ErpSection title="Record the count" padded collapsible={false}>
      <ErpStack tight>
        <ErpColumns
          from="md"
          template="12rem minmax(0, 1fr)"
          className="gap-[var(--erp-gap,0.5rem)]"
        >
          <Field label="Counted on">
            <TextInput
              type="date"
              value={countedOn}
              max={localIsoDay()}
              onChange={(e) => onCountedOn(e.target.value)}
            />
          </Field>
          <Field label="Notes">
            <TextArea rows={2} value={notes} onChange={(e) => onNotes(e.target.value)} />
          </Field>
        </ErpColumns>
        {error && <ErpFormError>{error}</ErpFormError>}
        <ErpToolbar
          label="Count actions"
          className="border-t border-edge pt-[var(--erp-gap,0.5rem)]"
          start={
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {type === 'full_count'
                ? `A full count records all ${countOf(summary.lines, 'line')}.`
                : `${countOf(summary.counted, 'counted line')} ${summary.counted === 1 ? 'is' : 'are'} recorded; the rest keep their stock.`}
            </span>
          }
          end={
            <Btn
              variant="primary"
              disabled={!canRecord}
              loading={saving}
              icon={<ClipboardCheckIcon className="size-3.5" />}
              onClick={onRecord}
            >
              {saving ? 'Recording…' : 'Record count'}
            </Btn>
          }
        />
      </ErpStack>
    </ErpSection>
  );
}
