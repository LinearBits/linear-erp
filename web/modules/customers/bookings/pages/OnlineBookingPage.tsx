import { useMemo, useState, type FormEvent } from 'react';
import {
  ExternalLinkIcon,
  GlobeIcon,
  Link2Icon,
  QrCodeIcon,
  RefreshCcwIcon,
  SaveIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  Notice,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { collectPages } from '@erp/kit/collectPages';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { QrSvg } from '@erp/components/QrSvg';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ChoiceList, OpeningHoursField, type Choice } from '../components/OnlineBookingFields';
import {
  bookingLink,
  draftOf,
  draftProblem,
  type BookingPageDraft,
  type BookingPageSettings,
} from '../lib/onlineBooking';

const LEFT = new Set(['terminated', 'resigned', 'inactive']);
const text = (value: unknown) => (typeof value === 'string' ? value : '');

function employeeName(row: ErpRecord): string {
  return (
    text(row['full_name']) ||
    [text(row['first_name']), text(row['last_name'])].filter(Boolean).join(' ') ||
    'Unnamed'
  );
}

function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/**
 * `/erp/bookings/online`: the company's own booking page. It is closed until
 * switched on here; customers who have the link pick a service and a free time.
 */
export default function OnlineBookingPage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const canEdit = can('bookingservices:edit');
  const page = useErpResource('fn:getBookingPage:', (signal) =>
    callErpFunction<BookingPageSettings>('getBookingPage', {}, signal),
  );
  const services = useErpResource('entity:BookingService:online-booking', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('BookingService', {
          filter: { status: 'active' },
          sort: 'name',
          page,
          size,
          fields: ['id', 'name', 'duration_minutes', 'price'],
          signal,
        }),
      { size: 100, maxPages: 10 },
    ),
  );
  const seesStaff = can('employees:view');
  const staff = useErpResource(seesStaff ? 'entity:Employee:online-booking' : null, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('Employee', {
          sort: 'full_name',
          page,
          size,
          fields: ['id', 'full_name', 'first_name', 'last_name', 'employment_status'],
          signal,
        }),
      { size: 100, maxPages: 10 },
    ),
  );
  const [changes, setChanges] = useState<Partial<BookingPageDraft>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [replacing, setReplacing] = useState(false);
  const [showQr, setShowQr] = useState(false);
  const dirty = Object.keys(changes).length > 0;
  const { prompt } = useUnsavedChanges(dirty);

  const serviceChoices = useMemo<readonly Choice[]>(
    () =>
      (services.data?.items ?? []).map((row) => ({
        id: String(row.id),
        label: text(row['name']) || 'Unnamed',
        note: [
          `${Number(row['duration_minutes']) || 30} min`,
          Number(row['price']) > 0 ? formatMoney(Number(row['price']), currency) : '',
        ]
          .filter(Boolean)
          .join(' · '),
      })),
    [services.data, currency],
  );
  const staffChoices = useMemo<readonly Choice[]>(
    () =>
      (staff.data?.items ?? [])
        .filter((row) => !LEFT.has(text(row['employment_status']).toLowerCase()))
        .map((row) => ({ id: String(row.id), label: employeeName(row) })),
    [staff.data],
  );

  const saved = page.data;
  const draft: BookingPageDraft | null = saved ? { ...draftOf(saved), ...changes } : null;
  const problem = draft ? draftProblem(draft) : '';
  const url = saved ? bookingLink(saved.link, window.location.origin) : '';
  const set = <K extends keyof BookingPageDraft>(key: K, value: BookingPageDraft[K]) =>
    setChanges((prev) => ({ ...prev, [key]: value }));

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!draft || !canEdit || saving || !dirty) return;
    if (problem) {
      setError(problem);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const latest = await callErpFunction<BookingPageSettings>('saveBookingPage', draft);
      if (latest?.link)
        await page.mutateOptimistic(latest, async () => undefined, { revalidate: false });
      else page.reload();
      setChanges((current) =>
        Object.fromEntries(
          Object.entries(current).filter(
            ([key, value]) => value !== changes[key as keyof BookingPageDraft],
          ),
        ),
      );
      toast.push(draft.open ? 'Your booking page is open.' : 'Booking page saved.', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save the booking page.'));
    } finally {
      setSaving(false);
    }
  };

  const replaceLink = async () => {
    if (!saved || !canEdit || saving) return;
    setSaving(true);
    try {
      const latest = await callErpFunction<BookingPageSettings>('replaceBookingPageLink', {});
      if (latest?.link)
        await page.mutateOptimistic(latest, async () => undefined, { revalidate: false });
      else page.reload();
      toast.push('The page has a new link. The old one no longer works.', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not make a new link.'), 'error');
    } finally {
      setSaving(false);
      setReplacing(false);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={GlobeIcon}
      eyebrow="Bookings"
      title="Online booking"
      description="A page of your own where customers book an appointment. It shows your services and free times, never who else is booked."
      actions={
        <RefreshButton loading={page.loading} onClick={page.reload} updatedAt={page.updatedAt} />
      }
    >
      {page.error && !page.data ? (
        <LoadFailed
          title="Could not load the booking page."
          error={page.error}
          onRetry={page.reload}
        />
      ) : !saved || !draft ? (
        <Skeleton className="h-72 w-full max-w-3xl" />
      ) : (
        <ErpStack as="form" onSubmit={(e) => void save(e)} className="max-w-3xl">
          {page.data && page.lastError && (
            <RefreshFailed
              quiet
              what="the booking page"
              error={page.lastError}
              onRetry={page.reload}
            />
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          <ErpSection
            title="Your booking page"
            description="Put the link on your site, in a message or on a printed card."
            padded
            stack
          >
            <ErpSwitch
              label="Take bookings online"
              hint="Off: nobody can open the page, even with the link."
              checked={draft.open}
              disabled={!canEdit}
              onChange={(next) => set('open', next)}
            />
            {url ? (
              <div className="flex flex-wrap items-center gap-2">
                <code className={cn(chromeText.sm, 'min-w-0 break-all text-ink')}>{url}</code>
                <CopyButton value={url} label="Copy the booking link" text="Copy" />
                {saved.open && (
                  <a
                    href={url}
                    target="_blank"
                    rel="noreferrer"
                    className={cn(
                      chromeText.xs,
                      'inline-flex items-center gap-1 text-accent hover:underline',
                    )}
                  >
                    <ExternalLinkIcon aria-hidden="true" className="size-3" />
                    Open it
                  </a>
                )}
                {saved.open && (
                  <Btn
                    variant="quiet"
                    size="xs"
                    aria-expanded={showQr}
                    icon={<QrCodeIcon className="size-3.5" />}
                    onClick={() => setShowQr(!showQr)}
                  >
                    {showQr ? 'Hide QR code' : 'Show QR code'}
                  </Btn>
                )}
                {canEdit && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    icon={<RefreshCcwIcon aria-hidden="true" className="size-3" />}
                    disabled={saving}
                    onClick={() => setReplacing(true)}
                  >
                    New link
                  </Btn>
                )}
                {saved.open && showQr && (
                  <div className="basis-full">
                    <div className="inline-block rounded bg-white p-5">
                      <QrSvg value={url} size={192} label="Public booking QR code" />
                    </div>
                  </div>
                )}
              </div>
            ) : (
              <p className={cn(chromeText.sm, 'm-0 inline-flex items-center gap-1.5 text-ink3')}>
                <Link2Icon aria-hidden="true" className="size-3.5" />
                The page gets its link when you save it.
              </p>
            )}
            {draft.open && !saved.emails_on && (
              <Notice
                badge="Emails are off"
                badgeTone="warning"
                title="Customers get no confirmation by email"
                description="They see the booking on screen once. Switch on appointment emails so they also get a confirmation, a reminder and their own link to change it."
                actions={
                  <ButtonLink to={erpModulePath('settings', 'configure/bookings')}>
                    Bookings settings
                  </ButtonLink>
                }
              />
            )}
          </ErpSection>

          <ErpSection
            title="Services"
            description="What customers can book, with its length and price."
            padded
          >
            {services.data?.truncated && (
              <p className={cn(chromeText.xs, 'text-warn')}>
                Only the first 1,000 services are listed.
              </p>
            )}
            {services.error && !services.data ? (
              <LoadFailed
                title="Could not load the services."
                error={services.error}
                onRetry={services.reload}
              />
            ) : !services.data ? (
              <Skeleton className="h-16 w-full" />
            ) : serviceChoices.length === 0 && draft.service_ids.length === 0 ? (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
                There are no active services yet.{' '}
                <ButtonLink
                  to={`${erpModulePath('bookings', 'services')}?new=1`}
                  size="xs"
                  variant="quiet"
                >
                  Add a service
                </ButtonLink>
              </p>
            ) : (
              <ChoiceList
                legend="Services on the page"
                options={serviceChoices}
                value={draft.service_ids}
                disabled={!canEdit}
                onChange={(next) => set('service_ids', next)}
              />
            )}
          </ErpSection>

          <ErpSection
            title="Who takes the bookings"
            description="A booking goes to the first of them who is free, in the order you tick them. Customers do not see their names."
            padded
          >
            {staff.data?.truncated && (
              <p className={cn(chromeText.xs, 'text-warn')}>
                Only the first 1,000 employees are listed.
              </p>
            )}
            {!seesStaff ? (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
                {`${draft.staff_ids.length} chosen. Somebody who may see employees can change this.`}
              </p>
            ) : staff.error && !staff.data ? (
              <LoadFailed
                title="Could not load the staff."
                error={staff.error}
                onRetry={staff.reload}
              />
            ) : !staff.data ? (
              <Skeleton className="h-16 w-full" />
            ) : staffChoices.length === 0 && draft.staff_ids.length === 0 ? (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
                Add an employee first: every online booking needs somebody to take it.
              </p>
            ) : (
              <ChoiceList
                legend="Staff who take online bookings"
                ordered
                options={staffChoices}
                value={draft.staff_ids}
                disabled={!canEdit}
                onChange={(next) => set('staff_ids', next)}
              />
            )}
          </ErpSection>

          <ErpSection
            title="Opening hours"
            description="In your company’s time zone. Company holidays and approved leave are left out by themselves."
            padded
          >
            <OpeningHoursField
              value={draft.hours}
              disabled={!canEdit}
              onChange={(next) => set('hours', next)}
            />
          </ErpSection>

          <ErpSection title="Rules" description="Which times customers can pick." padded stack>
            <ErpGrid min="12rem">
              <Field label="Offer a time every (minutes)">
                <TextInput
                  placeholder="30"
                  type="number"
                  min="5"
                  max="240"
                  step="1"
                  disabled={!canEdit}
                  value={Number.isFinite(draft.slot_minutes) ? String(draft.slot_minutes) : ''}
                  onChange={(e) =>
                    set(
                      'slot_minutes',
                      e.target.value.trim() === '' ? Number.NaN : Number(e.target.value),
                    )
                  }
                />
              </Field>
              <Field
                label="Notice (hours)"
                hint="The latest a customer can book, move or cancel before the visit."
              >
                <TextInput
                  placeholder="4"
                  type="number"
                  min="0"
                  max="336"
                  disabled={!canEdit}
                  value={Number.isFinite(draft.notice_hours) ? String(draft.notice_hours) : ''}
                  onChange={(e) =>
                    set(
                      'notice_hours',
                      e.target.value.trim() === '' ? Number.NaN : Number(e.target.value),
                    )
                  }
                />
              </Field>
              <Field label="Days ahead" hint="How far into the future they can book.">
                <TextInput
                  placeholder="60"
                  type="number"
                  min="1"
                  max="365"
                  disabled={!canEdit}
                  value={Number.isFinite(draft.days_ahead) ? String(draft.days_ahead) : ''}
                  onChange={(e) =>
                    set(
                      'days_ahead',
                      e.target.value.trim() === '' ? Number.NaN : Number(e.target.value),
                    )
                  }
                />
              </Field>
            </ErpGrid>
            <Field label="A word to your customers" hint="Shown at the top of the page.">
              <TextArea
                rows={3}
                maxLength={500}
                disabled={!canEdit}
                value={draft.message}
                placeholder="e.g. Ring the bell at the side door."
                onChange={(e) => set('message', e.target.value)}
              />
            </Field>
          </ErpSection>

          {canEdit && (
            <div className="flex flex-wrap items-center gap-2">
              <Btn
                type="submit"
                variant="primary"
                disabled={!dirty}
                loading={saving}
                icon={<SaveIcon aria-hidden="true" className="size-3.5" />}
              >
                Save
              </Btn>
              {dirty && (
                <Btn
                  variant="quiet"
                  disabled={saving}
                  onClick={() => {
                    setChanges({});
                    setError(null);
                  }}
                >
                  Discard
                </Btn>
              )}
            </div>
          )}
        </ErpStack>
      )}
      <ConfirmDialog
        open={replacing}
        title="Give the page a new link?"
        body="The current link stops working at once, wherever you shared it. Bookings already made are kept, and customers can still open their own."
        confirmLabel="Make a new link"
        cancelLabel="Keep this one"
        tone="primary"
        busy={saving}
        onConfirm={() => void replaceLink()}
        onClose={() => setReplacing(false)}
      />
      {prompt}
    </ErpPage>
  );
}
