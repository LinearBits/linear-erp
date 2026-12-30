import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { CalendarCheckIcon, CalendarClockIcon, CheckIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { Segments } from '@erp/components/Segments';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { CappedNote, RowsSkeleton } from '../components/ListParts';
import { NextStepSheet } from '../components/NextStepSheet';
import {
  byDay,
  fetchFollowUps,
  finishFollowUp,
  followUpsKey,
  type FollowUp,
} from '../lib/enquiries';
import { profilePath } from '../lib/format';

const WEEK = 7;
const followUpKey = (item: FollowUp) => `${item.kind}:${item.id}`;

/**
 * `/erp/customers/follow-ups`: whom to call today. The next steps of open
 * enquiries and the follow-ups logged with calls and visits, on one list.
 */
export default function FollowUpsPage() {
  const toast = useToast();
  const can = useErpCan();
  const [mine, setMine] = useScreenPref<boolean>('followUpsMine', false);
  const [ahead, setAhead] = useScreenPref<boolean>('followUpsAhead', false);
  const [query, setQuery] = useState('');
  const [kind, setKind] = useState<'all' | FollowUp['kind']>('all');
  const [when, setWhen] = useState<'all' | 'today' | 'late' | 'soon'>('all');
  const clearFilters = () => {
    setQuery('');
    setKind('all');
    setWhen('all');
  };
  const [next, setNext] = useState<FollowUp | null>(null);
  const [busy, setBusy] = useState<ReadonlySet<string>>(new Set());
  const [extra, setExtra] = useState<readonly FollowUp[]>([]);
  const [loadingMore, setLoadingMore] = useState(false);
  const moreAbort = useRef<AbortController | null>(null);
  const days = ahead ? WEEK : 0;
  const due = useErpResource(followUpsKey(mine, days), (signal) =>
    fetchFollowUps(mine, days, signal),
  );
  useEffect(() => {
    moreAbort.current?.abort();
    setExtra([]);
  }, [mine, days, due.data]);
  useEffect(() => () => moreAbort.current?.abort(), []);
  const today = due.data?.today ?? '';
  const list = useMemo(() => {
    const base = due.data?.follow_ups ?? [];
    if (extra.length === 0) return base;
    const seen = new Set(base.map(followUpKey));
    return [
      ...base,
      ...extra.filter((item) => {
        const key = followUpKey(item);
        if (seen.has(key)) return false;
        seen.add(key);
        return true;
      }),
    ];
  }, [due.data?.follow_ups, extra]);
  const matches = matchTerms(query);
  const visible = list.filter((item) => {
    const timing = item.due_on < today ? 'late' : item.due_on === today ? 'today' : 'soon';
    return (
      (kind === 'all' || kind === item.kind) &&
      (when === 'all' || when === timing) &&
      matches(
        item.name.trim() || 'No name',
        item.todo ?? '',
        item.about,
        item.phone ?? '',
        item.email ?? '',
        item.owner_name ?? '',
      )
    );
  });
  const total = due.data?.total ?? 0;
  const offset = (due.data?.follow_ups.length ?? 0) + extra.length;
  const loadMore = async () => {
    if (loadingMore || offset >= total) return;
    moreAbort.current?.abort();
    const ctrl = new AbortController();
    moreAbort.current = ctrl;
    setLoadingMore(true);
    try {
      const page = await fetchFollowUps(mine, days, ctrl.signal, { offset });
      if (!ctrl.signal.aborted) {
        setExtra((prev) => [...prev, ...page.follow_ups]);
      }
    } catch (err) {
      if (!ctrl.signal.aborted) {
        toast.push(
          err instanceof Error && err.message ? err.message : 'Could not load more follow-ups.',
          'error',
        );
      }
    } finally {
      if (moreAbort.current === ctrl) {
        moreAbort.current = null;
        setLoadingMore(false);
      }
    }
  };
  const enquiries = erpModulePath('customers', 'enquiries');

  const finish = async (item: FollowUp) => {
    if (item.kind === 'enquiry') {
      setNext(item);
      return;
    }
    const key = followUpKey(item);
    setBusy((current) => new Set(current).add(key));
    try {
      await finishFollowUp(item);
      toast.push('Followed up', 'success');
    } catch (err) {
      toast.push(err instanceof Error && err.message ? err.message : 'It was not saved.', 'error');
    } finally {
      setBusy((current) => {
        const remaining = new Set(current);
        remaining.delete(key);
        return remaining;
      });
    }
  };
  const mayFinish = (item: FollowUp) =>
    can('customerenquiry:edit') && (item.kind === 'enquiry' || can('customers:edit'));

  return (
    <ErpPage
      size="default"
      icon={CalendarClockIcon}
      eyebrow="Customers"
      title="Follow-ups"
      description={
        ahead
          ? 'Follow-ups through the next 7 days.'
          : 'Whom you said you would call, write to or visit, up to today.'
      }
      actions={
        <>
          <ButtonLink variant="quiet" to={enquiries}>
            All enquiries
          </ButtonLink>
          <RefreshButton loading={due.loading} onClick={due.reload} updatedAt={due.updatedAt} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Which follow-ups"
          start={
            <>
              <ErpSwitch label="Only mine" checked={mine} onChange={setMine} />
              <ErpSwitch
                label="Also the next 7 days"
                checked={ahead}
                onChange={(checked) => {
                  setAhead(checked);
                  if (!checked && when === 'soon') setWhen('all');
                }}
              />
              <Segments
                label="Due date"
                value={when}
                onChange={setWhen}
                options={[
                  { value: 'all', label: 'All dates' },
                  { value: 'today', label: 'Today' },
                  { value: 'late', label: 'Overdue' },
                  ...(ahead ? [{ value: 'soon' as const, label: 'Coming up' }] : []),
                ]}
              />
            </>
          }
        />
        {list.length > 0 && (
          <ErpToolbar
            label="Find follow-ups"
            start={
              <>
                <SearchField
                  label="Search follow-ups"
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  slashFocus
                  className="w-full max-w-sm"
                />
                <Segments
                  label="Follow-up type"
                  value={kind}
                  onChange={setKind}
                  options={[
                    { value: 'all', label: 'All types' },
                    { value: 'enquiry', label: 'Enquiries' },
                    { value: 'contact', label: 'Contacts' },
                  ]}
                />
              </>
            }
            end={
              <span role="status" className={cn(chromeText.sm, 'text-ink2')}>
                {visible.length} of {list.length} loaded
              </span>
            }
          />
        )}
        {due.data && due.lastError && (
          <RefreshFailed quiet what="the follow-ups" error={due.lastError} onRetry={due.reload} />
        )}
        {due.error && !due.data ? (
          <LoadFailed
            title="Could not load the follow-ups."
            error={due.error}
            onRetry={due.reload}
          />
        ) : !due.data ? (
          <RowsSkeleton count={5} rowClassName="h-14" label="Loading the follow-ups" />
        ) : list.length === 0 ? (
          <EmptyState
            icon={<CalendarCheckIcon />}
            title="Nobody is waiting for you"
            hint="Give an enquiry a next step, or log a call with a follow-up day, and it is here on that day."
            action={<ButtonLink to={enquiries}>Open enquiries</ButtonLink>}
          />
        ) : visible.length === 0 ? (
          <EmptyState
            icon={<CalendarClockIcon />}
            title="No matching follow-ups"
            hint={
              offset < total
                ? 'Load more follow-ups or clear the filters.'
                : 'Try another search, date or type.'
            }
            action={<Btn onClick={clearFilters}>Clear filters</Btn>}
          />
        ) : (
          byDay(visible, today).map((group) => (
            <ErpSection
              key={group.title}
              title={group.title}
              count={group.items.length}
              bodyClassName="p-1.5"
              landmark
            >
              <ul className="m-0 flex list-none flex-col p-0" aria-label={group.title}>
                {group.items.map((item) => (
                  <Row
                    key={followUpKey(item)}
                    item={item}
                    showDay={group.title !== 'Today'}
                    late={group.late === true}
                    busy={busy.has(followUpKey(item))}
                    onFinish={mayFinish(item) ? () => void finish(item) : undefined}
                  />
                ))}
              </ul>
            </ErpSection>
          ))
        )}
        {offset < total && (
          <div className="flex flex-wrap items-center gap-3">
            <CappedNote shown={list.length} total={total} one="follow-up" />
            <Btn size="xs" variant="quiet" loading={loadingMore} onClick={() => void loadMore()}>
              Load more
            </Btn>
          </div>
        )}
      </ErpStack>
      {next && <NextStepSheet item={next} today={today} onClose={() => setNext(null)} />}
    </ErpPage>
  );
}

function Row({
  item,
  showDay,
  late,
  busy,
  onFinish,
}: {
  readonly item: FollowUp;
  readonly showDay: boolean;
  readonly late: boolean;
  readonly busy: boolean;
  readonly onFinish: (() => void) | undefined;
}) {
  const opens =
    item.kind === 'enquiry'
      ? `${erpModulePath('customers', 'enquiry')}?id=${encodeURIComponent(item.id)}`
      : item.customer_id
        ? profilePath(item.customer_id)
        : null;
  const name = item.name.trim() || 'No name';
  return (
    <li className="flex items-start justify-between gap-2 rounded-[calc(var(--radius)-2px)] px-1.5 py-2 hover:bg-panel2">
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className={cn(chromeText.sm, 'flex flex-wrap items-baseline gap-x-2')}>
          {opens ? (
            <Link to={opens} className={cn(focusRing, 'break-words font-medium text-ink')}>
              {name}
            </Link>
          ) : (
            <span className="break-words font-medium text-ink">{name}</span>
          )}
          {item.todo && <span className="break-words text-ink">{item.todo}</span>}
        </span>
        <span className={cn(chromeText.xs, 'flex flex-wrap gap-x-3 text-ink3')}>
          {showDay && (
            <span className={late ? 'font-medium text-bad' : undefined}>
              <Timestamp value={item.due_on} show="day" />
            </span>
          )}
          {item.about && <span className="break-words">{item.about}</span>}
          {item.phone && <a href={`tel:${item.phone.replace(/\s/g, '')}`}>{item.phone}</a>}
          {item.email && (
            <a className="break-all" href={`mailto:${item.email}`}>
              {item.email}
            </a>
          )}
          {item.owner_name && <span>{item.owner_name}</span>}
        </span>
      </div>
      {onFinish && (
        <Btn
          size="xs"
          loading={busy}
          icon={<CheckIcon className="size-3.5" />}
          aria-label={`Done: ${name}`}
          onClick={onFinish}
        >
          Done
        </Btn>
      )}
    </li>
  );
}
