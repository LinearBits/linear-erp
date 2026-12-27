import { useId, useRef, useState, type FormEvent } from 'react';
import { ClockIcon, HourglassIcon, UserPlusIcon, UsersIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { HEADING_CONTROL, useFocusRescue } from '@erp/components/focusRescue';
import { fittingLayouts, type LayoutOccupancy, type WaitingParty } from '../lib/floor';
import { waitedLabel } from '../lib/labels';
import { InspectorBlock } from './InspectorBlock';

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

function WaitingRow({
  waiting,
  occupancy,
  maySeat,
  onOpen,
}: {
  readonly waiting: WaitingParty;
  readonly occupancy: readonly LayoutOccupancy[];
  readonly maySeat: boolean;
  readonly onOpen: (id: string) => void;
}) {
  const toast = useToast();
  const [layoutId, setLayoutId] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fits = fittingLayouts(occupancy, waiting.party);
  const chosen = fits.find((layout) => layout.id === layoutId)?.id ?? fits[0]?.id ?? '';
  const id = typeof waiting.record.id === 'string' ? waiting.record.id : '';
  const name =
    typeof waiting.record['name'] === 'string' && waiting.record['name'].trim()
      ? waiting.record['name'].trim()
      : 'Walk-in';

  const seat = async () => {
    if (!id || !chosen || busy) return;
    setBusy(true);
    setError(null);
    try {
      // One save, so a refusal leaves the party waiting: the server checks a table there is free
      // and fits the party before it records either the table or the seating.
      await updateEntity('Reservation', id, { table_layout_id: chosen, status: 'completed' });
      toast.push(`${name} seated`, 'success');
      invalidateErpResources('entity:Reservation:');
    } catch (err) {
      setError(errorText(err, 'The party was not seated.'));
      invalidateErpResources('entity:Reservation:');
    } finally {
      setBusy(false);
    }
  };

  return (
    <li data-row-key={id} className="flex flex-col gap-1.5 px-2 py-1.5">
      <div className="flex items-center gap-2">
        <button
          tabIndex={0}
          type="button"
          onClick={() => id && onOpen(id)}
          className={cn(
            focusRing,
            chromeText.sm,
            'min-w-0 flex-1 truncate rounded-sm text-start font-medium text-ink hover:underline',
          )}
        >
          {name}
        </button>
        <span className={cn(chromeText.xs, 'erp-num flex items-center gap-0.5 text-ink2')}>
          <UsersIcon aria-hidden="true" className="size-3" />
          {formatCount(waiting.party)}
        </span>
        <span
          className={cn(
            chromeText.xs,
            'erp-num flex items-center gap-0.5',
            waiting.waitedMinutes >= 30
              ? 'text-bad'
              : waiting.waitedMinutes >= 15
                ? 'text-warn'
                : 'text-ink3',
          )}
        >
          <ClockIcon aria-hidden="true" className="size-3" />
          {waitedLabel(waiting.waitedMinutes)}
        </span>
      </div>
      {maySeat && (
        <div className="flex items-center gap-1.5" data-print="hide">
          <select
            aria-label={`Table for ${name}`}
            className={cn(INPUT_CLS, 'min-w-0 flex-1')}
            value={chosen}
            disabled={fits.length === 0 || busy}
            onChange={(e) => setLayoutId(e.target.value)}
          >
            {fits.length === 0 ? (
              <option value="">No free table fits {formatCount(waiting.party)}</option>
            ) : (
              fits.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.name} · {formatCount(l.free)} free
                </option>
              ))
            )}
          </select>
          <Btn
            variant="primary"
            disabled={fits.length === 0 && !busy}
            loading={busy}
            onClick={() => void seat()}
          >
            Seat
          </Btn>
        </div>
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
    </li>
  );
}

/**
 * The waitlist (linear-erp hub's walk-ins): a party waiting for a table is a
 * pending reservation with no table. Seating one gives it a layout with a free
 * table that fits, then records it seated.
 */
export function WaitlistPanel({
  waiting,
  occupancy,
  onOpen,
}: {
  readonly waiting: readonly WaitingParty[];
  readonly occupancy: readonly LayoutOccupancy[];
  readonly onOpen: (id: string) => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const mayAdd = can('reservations:create');
  const maySeat = can('reservations:update');
  const [name, setName] = useState('');
  const [party, setParty] = useState('2');
  const [phone, setPhone] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [partyError, setPartyError] = useState<string | null>(null);
  const partyErrorId = useId();
  const nameField = useRef<HTMLInputElement>(null);
  const partyField = useRef<HTMLInputElement>(null);
  const body = useRef<HTMLDivElement>(null);
  useFocusRescue(body, {
    fallback: () =>
      nameField.current ??
      body.current?.closest('.erp-section')?.querySelector<HTMLElement>(HEADING_CONTROL),
  });

  const add = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const size = Math.floor(Number(party));
    if (!(size > 0)) {
      setError(null);
      setPartyError('Enter how many are in the party.');
      partyField.current?.focus();
      return;
    }
    setBusy(true);
    setError(null);
    setPartyError(null);
    try {
      await createEntity('Reservation', {
        name: name.trim() || 'Walk-in',
        party_size: size,
        reservation_time: new Date().toISOString(),
        status: 'pending',
        ...(phone.trim() ? { contact_phone: phone.trim() } : {}),
      });
      toast.push('Added to the waitlist', 'success');
      setName('');
      setPhone('');
      setParty('2');
      nameField.current?.focus();
      invalidateErpResources('entity:Reservation:');
    } catch (err) {
      setError(errorText(err, 'The party was not added.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <InspectorBlock id="waitlist" title="Waitlist" count={waiting.length}>
      <div ref={body}>
        {mayAdd && (
          <form
            onSubmit={(e) => void add(e)}
            className="flex flex-col gap-1.5 border-b border-edge p-2"
            data-print="hide"
          >
            {error && <ErpFormError>{error}</ErpFormError>}
            <div className="grid grid-cols-[1fr_3.5rem] gap-1.5">
              <TextInput
                ref={nameField}
                name="name"
                aria-label="Name"
                placeholder="Name"
                autoComplete="off"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              <TextInput
                placeholder="4"
                ref={partyField}
                name="party"
                aria-label="Party size"
                aria-required="true"
                aria-invalid={partyError ? true : undefined}
                aria-describedby={partyError ? partyErrorId : undefined}
                inputMode="numeric"
                autoComplete="off"
                value={party}
                onChange={(e) => {
                  setParty(e.target.value);
                  setPartyError(null);
                }}
              />
            </div>
            {partyError && (
              <p id={partyErrorId} role="alert" className={cn(chromeText.xs, 'text-bad')}>
                {partyError}
              </p>
            )}
            <div className="flex gap-1.5">
              <TextInput
                name="phone"
                aria-label="Phone"
                type="tel"
                placeholder="Phone to call them back"
                autoComplete="off"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
              />
              <Btn
                type="submit"
                variant="ghost"
                loading={busy}
                icon={<UserPlusIcon className="size-3" />}
              >
                Add
              </Btn>
            </div>
          </form>
        )}
        {waiting.length === 0 ? (
          <EmptyState
            className="py-4"
            icon={<HourglassIcon />}
            title="Nobody is waiting."
            hint="Add a walk-in party when the floor is full."
          />
        ) : (
          <ol aria-label="Waiting parties" className="flex flex-col divide-y divide-edge">
            {waiting.map((w) => (
              <WaitingRow
                key={String(w.record.id)}
                waiting={w}
                occupancy={occupancy}
                maySeat={maySeat}
                onOpen={onOpen}
              />
            ))}
          </ol>
        )}
      </div>
    </InspectorBlock>
  );
}
