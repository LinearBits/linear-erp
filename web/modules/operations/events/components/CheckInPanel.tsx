import { useLayoutEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { CheckCircle2Icon, SearchIcon, XCircleIcon } from 'lucide-react';
import { announce, Btn, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpFormError } from '@erp/components/ErpFormError';
import { FieldValue, type FieldValueContext } from '@erp/components/FieldValue';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { useSlashFocus } from '@erp/components/pageKeys';
import { Timestamp } from '@erp/components/Timestamp';
import { verdictFor } from '../lib/attendance';
import { errorText, TICKET_READ_FIELDS } from '../lib/boxOffice';
import { TICKET_FIELDS } from '../lib/tickets';
import { ResultNote } from './ResultNote';

const SHOWN_FIELDS = TICKET_FIELDS.filter(
  (f) => f.key !== 'ticket_code' && f.key !== 'void_reason',
);
const LOG_SIZE = 8;

interface DoorEntry {
  readonly id: number;
  readonly code: string;
  readonly holder: string;
  readonly admitted: boolean;
  readonly reason: string;
  readonly at: Date;
}

const holderOf = (ticket: ErpRecord | null | undefined) =>
  typeof ticket?.['name'] === 'string' ? ticket['name'].trim() : '';

/**
 * Checks a ticket in by its code with `redeemTicket`. With "admit on scan" a
 * valid code is checked in at once, and the field is ready for the next one.
 * `/` jumps to the code field.
 */
export function CheckInPanel({
  canCheckIn,
  eventId,
  autoFocus = true,
}: {
  readonly canCheckIn: boolean;
  readonly eventId: string;
  readonly autoFocus?: boolean;
}) {
  const codeRef = useRef<HTMLInputElement>(null);
  const nextId = useRef(0);
  const [input, setInput] = useState('');
  const [code, setCode] = useState('');
  const [auto, setAuto] = useScreenPref<boolean>('admitOnScan', true);
  const [working, setWorking] = useState(0);
  const busy = working > 0;
  const queue = useRef<{ readonly scanned: string; readonly eventId: string }[]>([]);
  const draining = useRef(false);
  const admittingRef = useRef(new Set<string>());
  const [error, setError] = useState<string | null>(null);
  const [failedCode, setFailedCode] = useState('');
  const [holder, setHolder] = useState('');
  const [holderQuery, setHolderQuery] = useState('');
  const [log, setLog] = useState<readonly DoorEntry[]>([]);
  const active = useRef(true);
  useLayoutEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      queue.current = [];
    };
  }, []);
  useSlashFocus(codeRef);
  const holders = useErpResource(
    eventId && holderQuery ? `entity:IssuedTicket:holder:${eventId}:${holderQuery}` : null,
    (signal) =>
      listEntities('IssuedTicket', {
        filter: { event_id: eventId },
        q: holderQuery,
        searchFields: ['name'],
        size: 10,
        fields: ['id', 'name', 'ticket_code', 'status'],
        signal,
      }),
  );
  const found = useErpResource(code ? `entity:IssuedTicket:code:${code}` : null, (signal) =>
    listEntities('IssuedTicket', {
      size: 1,
      filter: { ticket_code: code },
      fields: TICKET_READ_FIELDS,
      signal,
    }),
  );
  const ticket = found.data?.items[0];
  const refLabels = useRefLabels(SHOWN_FIELDS, ticket ? [ticket] : []);
  const fallbackCurrency = useErpCurrency();
  const context = useMemo<FieldValueContext>(
    () => ({ refLabels, fallbackCurrency }),
    [refLabels, fallbackCurrency],
  );
  const verdict = found.data ? verdictFor(ticket, eventId) : null;

  const record = (entry: Omit<DoorEntry, 'id' | 'at'>) => {
    const id = (nextId.current += 1);
    setLog((list) => [{ ...entry, id, at: new Date() }, ...list].slice(0, LOG_SIZE));
  };

  const admit = async (target: ErpRecord, scanned: string) => {
    const ticketId = String(target.id ?? '');
    if (!ticketId || admittingRef.current.has(ticketId)) return;
    admittingRef.current.add(ticketId);
    const holder = holderOf(target);
    try {
      await callErpFunction('redeemTicket', { id: target.id });
      record({ code: scanned, holder, admitted: true, reason: '' });
      setCode((shown) => (shown === scanned ? '' : shown));
      invalidateErpResources('entity:IssuedTicket:');
      if (active.current) codeRef.current?.focus();
    } catch (err) {
      record({
        code: scanned,
        holder,
        admitted: false,
        reason: errorText(err, 'Could not check the ticket in.'),
      });
    } finally {
      admittingRef.current.delete(ticketId);
    }
  };

  const checkIn = async (target: ErpRecord, scanned: string) => {
    setWorking((n) => n + 1);
    setError(null);
    try {
      await admit(target, scanned);
    } finally {
      setWorking((n) => n - 1);
    }
  };

  const lookUp = async (scanned: string, forEvent: string) => {
    try {
      const page = await listEntities('IssuedTicket', {
        size: 1,
        filter: { ticket_code: scanned },
        fields: TICKET_READ_FIELDS,
      });
      if (!active.current) return;
      const hit = verdictFor(page.items[0], forEvent);
      if (hit.kind === 'admit') {
        await admit(hit.ticket, scanned);
        return;
      }
      record({ code: scanned, holder: holderOf(hit.ticket), admitted: false, reason: hit.reason });
      setCode(scanned);
    } catch (err) {
      if (!active.current) return;
      const message = errorText(err, 'Could not look the ticket up.');
      setError(message);
      setFailedCode(scanned);
      announce(message);
    }
  };

  // Scans take turns: one made while the last is still being checked in is looked up next.
  const drain = async () => {
    if (draining.current) return;
    draining.current = true;
    setWorking((n) => n + 1);
    try {
      for (let next = queue.current.shift(); next; next = queue.current.shift()) {
        setCode('');
        setError(null);
        setFailedCode('');
        await lookUp(next.scanned, next.eventId);
      }
    } finally {
      draining.current = false;
      setWorking((n) => n - 1);
    }
  };

  const onSubmit = (event: FormEvent) => {
    event.preventDefault();
    // issueTicket draws codes in capitals; the field keeps a phone keyboard in lower case.
    const scanned = input.trim().toUpperCase();
    if (!scanned) return;
    setError(null);
    setFailedCode('');
    setInput('');
    if (!auto || !canCheckIn) {
      setCode(scanned);
      return;
    }
    queue.current.push({ scanned, eventId });
    void drain();
  };

  const [last, ...earlier] = log;
  return (
    <ErpSection
      id="check-in"
      title="Check in"
      landmark
      padded
      resetKeys={[eventId]}
      actions={<ErpSwitch label="Admit on scan" checked={auto} onChange={setAuto} />}
    >
      <ErpStack tight>
        <form className="flex items-end gap-2" onSubmit={onSubmit}>
          <Field label="Ticket code" className="min-w-0 flex-1">
            <input
              ref={codeRef}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              autoComplete="off"
              autoCapitalize="off"
              autoCorrect="off"
              spellCheck={false}
              enterKeyHint="go"
              aria-keyshortcuts="/"
              autoFocus={autoFocus}
              placeholder="Scan or type the code"
              className={cn(INPUT_CLS, 'shared-text-input font-mono')}
            />
          </Field>
          <Btn
            type="submit"
            variant="ghost"
            icon={<SearchIcon className="size-3.5" />}
            loading={busy && !input.trim()}
            disabled={!input.trim()}
          >
            {auto ? 'Admit' : 'Find'}
          </Btn>
        </form>
        {error && (
          <>
            <ErpFormError quiet>{error}</ErpFormError>
            {failedCode && (
              <Btn
                variant="quiet"
                disabled={busy}
                onClick={() => {
                  setError(null);
                  setCode(failedCode);
                  setFailedCode('');
                }}
              >
                Look up {failedCode} again
              </Btn>
            )}
          </>
        )}
        {eventId && (
          <details>
            <summary className={cn(chromeText.sm, 'cursor-pointer font-medium text-accent')}>
              Find by holder name
            </summary>
            <form
              className="mt-2 flex items-center gap-2"
              onSubmit={(event) => {
                event.preventDefault();
                setHolderQuery(holder.trim());
              }}
            >
              <SearchField
                label="Ticket holder"
                value={holder}
                onChange={(value) => {
                  setHolder(value);
                  setHolderQuery('');
                }}
                onClear={() => {
                  setHolder('');
                  setHolderQuery('');
                }}
                className="min-w-0 flex-1"
              />
              <Btn type="submit" variant="ghost" disabled={holder.trim().length < 2 || busy}>
                Search
              </Btn>
            </form>
            {holderQuery &&
              (holders.error ? (
                <LoadFailed
                  bare
                  title="Could not find ticket holders"
                  error={holders.error}
                  onRetry={holders.reload}
                />
              ) : holders.loading ? (
                <p role="status">Searching…</p>
              ) : holders.data?.items.length ? (
                <ul className="mt-2 flex flex-col gap-1">
                  {holders.data.items.map((row) => (
                    <li key={String(row.id)}>
                      <Btn
                        variant="quiet"
                        disabled={busy || typeof row['ticket_code'] !== 'string'}
                        onClick={() => {
                          setCode(String(row['ticket_code']));
                          setHolderQuery('');
                          setHolder('');
                        }}
                      >
                        {holderOf(row)} · {String(row['ticket_code'])} · {String(row['status'])}
                      </Btn>
                    </li>
                  ))}
                  {holders.data.total > holders.data.items.length && (
                    <li className={cn(chromeText.xs, 'text-ink3')}>
                      Refine the name to see other results.
                    </li>
                  )}
                </ul>
              ) : (
                <p role="status">No matching ticket holders.</p>
              ))}
          </details>
        )}
        {last && (
          <ResultNote
            tone={last.admitted ? 'good' : 'bad'}
            icon={last.admitted ? CheckCircle2Icon : XCircleIcon}
          >
            {last.admitted ? 'Admitted' : 'Refused'} {last.holder || 'ticket'} ·{' '}
            <span className="font-mono font-semibold">{last.code}</span>
            {!last.admitted && last.reason ? ` · ${last.reason}` : ''}
          </ResultNote>
        )}
        {found.error && (
          <LoadFailed
            title="Could not look the ticket up"
            error={found.error}
            onRetry={found.reload}
            bare
          />
        )}
        {code && !ticket && verdict?.kind === 'refuse' && (
          <p role="status" className={cn(chromeText.sm, 'text-warn')}>
            {verdict.reason}
          </p>
        )}
        {ticket && code && (
          <>
            <dl
              className={cn(
                chromeText.sm,
                'm-0 grid grid-cols-[minmax(7rem,auto)_1fr] gap-x-4 gap-y-2',
              )}
            >
              {SHOWN_FIELDS.map((field) => (
                <div key={field.key} className="contents">
                  <dt className="text-ink3">{field.label}</dt>
                  <dd className="m-0 min-w-0 break-words text-ink">
                    <FieldValue field={field} record={ticket} context={context} />
                  </dd>
                </div>
              ))}
            </dl>
            {verdict?.kind === 'admit' ? (
              <div>
                <Btn
                  variant="good"
                  icon={<CheckCircle2Icon className="size-3.5" />}
                  loading={busy}
                  disabled={!canCheckIn || found.loading}
                  onClick={() => void checkIn(ticket, code)}
                >
                  {busy ? 'Checking in…' : 'Check in'}
                </Btn>
              </div>
            ) : (
              verdict && <p className={cn(chromeText.sm, 'text-warn')}>{verdict.reason}</p>
            )}
          </>
        )}
        {earlier.length > 0 && (
          <ol aria-label="Recent at the door" className="flex flex-col gap-0.5">
            {earlier.map((entry) => (
              <li key={entry.id} className={cn(chromeText.xs, 'flex items-center gap-2 text-ink3')}>
                <Timestamp value={entry.at} show="time" className="tabular-nums" />
                <span className={entry.admitted ? 'text-good' : 'text-bad'}>
                  {entry.admitted ? 'In' : 'Refused'}
                </span>
                <span className="font-mono">{entry.code}</span>
                <span className="min-w-0 wrap-anywhere">{entry.holder}</span>
                {!entry.admitted && <span className="min-w-0 wrap-anywhere">{entry.reason}</span>}
              </li>
            ))}
          </ol>
        )}
      </ErpStack>
    </ErpSection>
  );
}
