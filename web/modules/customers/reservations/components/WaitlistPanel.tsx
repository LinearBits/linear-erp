import { useId, useRef, useState, type FormEvent } from 'react';
import { ClockIcon, HourglassIcon, PhoneIcon, UserPlusIcon, UsersIcon } from 'lucide-react';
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
import { SearchField } from '@erp/components/HubParts';
import { ErpSwitch } from '@erp/components/PageKit';
import { HEADING_CONTROL, useFocusRescue } from '@erp/components/focusRescue';
import { fittingLayouts, type LayoutOccupancy, type WaitingParty } from '../lib/floor';
import { waitedLabel } from '../lib/labels';
import { InspectorBlock } from './InspectorBlock';

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

function partyName(waiting: WaitingParty): string {
  const name = waiting.record['name'];
  return typeof name === 'string' && name.trim() ? name.trim() : 'Walk-in';
}

function phoneOf(waiting: WaitingParty): string {
  const phone = waiting.record['contact_phone'];
  return typeof phone === 'string' ? phone.trim() : '';
}

function WaitingRow({
  waiting,
  occupancy,
  maySeat,
  blocked,
  onOpen,
}: {
  readonly waiting: WaitingParty;
  readonly occupancy: readonly LayoutOccupancy[];
  readonly maySeat: boolean;
  readonly blocked: boolean;
  readonly onOpen: (id: string) => void;
}) {
  const toast = useToast();
  const [layoutId, setLayoutId] = useState('');
  const [busy, setBusy] = useState(false);
  const seating = useRef(false);
  const [seated, setSeated] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fits = waiting.party > 0 ? fittingLayouts(occupancy, waiting.party) : [];
  const chosen = fits.find((layout) => layout.id === layoutId)?.id ?? fits[0]?.id ?? '';
  const id = typeof waiting.record.id === 'string' ? waiting.record.id : '';
  const name = partyName(waiting);
  const phone = phoneOf(waiting).replace(/[\s().-]/g, '');
  const unavailable = !id || !chosen || blocked || seated;

  const seat = async () => {
    if (unavailable || seating.current || busy) return;
    seating.current = true;
    setBusy(true);
    setError(null);
    try {
      // One save, so a refusal leaves the party waiting: the server checks a table there is free
      // and fits the party before it records either the table or the seating.
      await updateEntity('Reservation', id, { table_layout_id: chosen, status: 'completed' });
      setSeated(true);
      toast.push(`${name} seated`, 'success');
      invalidateErpResources('entity:Reservation:');
    } catch (err) {
      setError(errorText(err, 'The party was not seated.'));
      invalidateErpResources('entity:Reservation:');
    } finally {
      seating.current = false;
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
        {/^\+?\d+$/.test(phone) && (
          <a
            className={cn(focusRing, 'rounded-sm text-ink2 hover:text-ink')}
            href={`tel:${phone}`}
            aria-label={`Call ${name}`}
            title={phoneOf(waiting)}
          >
            <PhoneIcon aria-hidden="true" className="size-4" />
          </a>
        )}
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
            disabled={unavailable || busy}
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
            disabled={unavailable && !busy}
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
  seatBlocked,
  onOpen,
}: {
  readonly waiting: readonly WaitingParty[];
  readonly occupancy: readonly LayoutOccupancy[];
  readonly seatBlocked?: string | undefined;
  readonly onOpen: (id: string) => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const mayAdd = can('reservations:create');
  const maySeat = can('reservations:update');
  const [name, setName] = useState('');
  const [party, setParty] = useState('2');
  const [phone, setPhone] = useState('');
  const [query, setQuery] = useState('');
  const [fitsOnly, setFitsOnly] = useState(false);
  const [busy, setBusy] = useState(false);
  const adding = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [partyError, setPartyError] = useState<string | null>(null);
  const partyErrorId = useId();
  const nameField = useRef<HTMLInputElement>(null);
  const partyField = useRef<HTMLInputElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const term = query.trim().toLowerCase();
  const digits = term.replace(/[\s()+.-]/g, '');
  const shown = waiting.filter((w) => {
    if (fitsOnly && !seatBlocked && (!w.party || !fittingLayouts(occupancy, w.party).length))
      return false;
    return (
      !term ||
      partyName(w).toLowerCase().includes(term) ||
      phoneOf(w).includes(term) ||
      (/^\d+$/.test(digits) && phoneOf(w).replace(/\D/g, '').includes(digits))
    );
  });
  useFocusRescue(body, {
    fallback: () =>
      nameField.current ??
      body.current?.closest('.erp-section')?.querySelector<HTMLElement>(HEADING_CONTROL),
  });

  const add = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || adding.current || !mayAdd) return;
    const size = Number(party);
    if (!/^\d+$/.test(party.trim()) || !Number.isSafeInteger(size) || size <= 0) {
      setError(null);
      setPartyError(
        size > 0 ? 'Use a whole number for the party size.' : 'Enter how many are in the party.',
      );
      partyField.current?.focus();
      return;
    }
    adding.current = true;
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
      setQuery('');
      setFitsOnly(false);
      nameField.current?.focus();
      invalidateErpResources('entity:Reservation:');
    } catch (err) {
      setError(errorText(err, 'The party was not added.'));
    } finally {
      adding.current = false;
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
                readOnly={busy}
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
                readOnly={busy}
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
                readOnly={busy}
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
        {waiting.length > 0 && (
          <div
            className="flex flex-wrap items-center gap-2 border-b border-edge p-2"
            data-print="hide"
          >
            <SearchField
              label="Search waitlist"
              placeholder="Name or phone"
              className="min-w-0 flex-1"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
            />
            {!seatBlocked && (
              <ErpSwitch label="Fits now" checked={fitsOnly} onChange={setFitsOnly} />
            )}
            {maySeat && seatBlocked && (
              <p role="status" className={cn(chromeText.xs, 'basis-full text-ink2')}>
                {seatBlocked}
              </p>
            )}
          </div>
        )}
        {waiting.length === 0 ? (
          <EmptyState
            className="py-4"
            icon={<HourglassIcon />}
            title="Nobody is waiting."
            hint="Add a walk-in party when the floor is full."
          />
        ) : shown.length === 0 ? (
          <EmptyState
            title="No matching parties."
            action={
              <Btn
                variant="quiet"
                onClick={() => {
                  setQuery('');
                  setFitsOnly(false);
                }}
              >
                Clear filters
              </Btn>
            }
          />
        ) : (
          <ol aria-label="Waiting parties" className="flex flex-col divide-y divide-edge">
            {shown.map((w) => (
              <WaitingRow
                key={String(w.record.id)}
                waiting={w}
                occupancy={occupancy}
                maySeat={maySeat}
                blocked={Boolean(seatBlocked)}
                onOpen={onOpen}
              />
            ))}
          </ol>
        )}
      </div>
    </InspectorBlock>
  );
}
