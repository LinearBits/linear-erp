import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { BellIcon, BellOffIcon, CheckCheckIcon, SlidersHorizontalIcon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  Pager,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpEmpty, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import {
  DEFAULT_GROUPING,
  groupNotifications,
  isNotificationGrouping,
  NOTIFICATION_GROUPINGS,
  type NotificationGroup,
  type NotificationGrouping,
} from '../lib/notificationGroups';
import { errorText, nextFocusId, recordId } from '../lib/records';
import {
  markAllNotificationsRead,
  markNotificationRead,
  markNotificationsRead,
  MAX_MARK_ALL,
  NOTIFICATION_FIELDS,
  NOTIFICATIONS_KEY,
} from '../lib/notifications';
import { ListSkeleton } from '../components/ListSkeleton';
import { NotificationRow } from '../components/NotificationRow';

const VIEWS = ['unread', 'all'] as const;
type View = (typeof VIEWS)[number];

const PAGE_SIZE = 40;
const PRIORITIES = ['', 'normal', 'high', 'urgent', 'critical'] as const;

/**
 * Where focus lands after marking read: a row (or its first enabled button),
 * else the heading; after a failure, back on the control that was used.
 */
interface FocusAfterMark {
  readonly id: string | null;
  readonly prefer: 'button' | 'row';
  readonly restore?: HTMLElement | null | undefined;
}

const focusedControl = (): HTMLElement | null =>
  document.activeElement instanceof HTMLElement && document.activeElement !== document.body
    ? document.activeElement
    : null;

const markedText = (count: number) => `${countOf(count, 'notification')} marked read`;

/**
 * `/erp/collaboration/notifications`: the viewer's own ERP inbox (linear-erp
 * `NotificationHub`), grouped by the day it arrived, the record it is about,
 * or its kind (`?group=`), each group foldable and markable read at once.
 */
export default function NotificationsPage() {
  const can = useErpCan();
  const toast = useToast();
  const mayMark = can('notifications:edit');
  const [rawGroup, setGroupParam] = useQueryParam<string>('group', DEFAULT_GROUPING);
  const grouping: NotificationGrouping = isNotificationGrouping(rawGroup)
    ? rawGroup
    : DEFAULT_GROUPING;
  const [view, setView] = useQueryParam<View>('show', 'unread', { allowed: VIEWS });
  const [query, setQuery, applied] = useQueryText('q');
  const [priority, setPriority] = useQueryParam<(typeof PRIORITIES)[number]>('priority', '', {
    allowed: PRIORITIES,
  });
  const [oldest, setOldest] = useQueryParam<'' | 'oldest'>('order', '', {
    allowed: ['', 'oldest'],
  });
  const filtered = Boolean(query.trim() || applied.trim() || priority);
  const scope = JSON.stringify([view, priority, oldest, applied]);
  const [paging, setPaging] = useState({
    scope,
    page: 0,
  });
  const page = paging.scope === scope ? paging.page : 0;
  const setPage = useCallback((next: number) => setPaging({ scope, page: next }), [scope]);
  const inboxHeading = useId();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const inboxRef = useRef<HTMLElement>(null);
  const focusAfterMark = useRef<FocusAfterMark | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [busyGroup, setBusyGroup] = useState<string | null>(null);
  const [markingAll, setMarkingAll] = useState(false);
  const [showPreviews, setShowPreviews] = useScreenPref<boolean>('messagePreviews', true);

  const list = useErpResource(`${NOTIFICATIONS_KEY}inbox:${view}:${page}:${scope}`, (signal) =>
    listEntities('Notification', {
      page: page + 1,
      size: PAGE_SIZE,
      sort: oldest ? 'created_at' : '-created_at',
      q: applied,
      searchFields: applied ? ['title', 'message'] : undefined,
      filter: {
        ...(view === 'unread' ? { is_read: false } : {}),
        ...(priority ? { priority } : {}),
      },
      fields: NOTIFICATION_FIELDS,
      signal,
    }),
  );
  const unread = useErpResource(`${NOTIFICATIONS_KEY}unread-count`, (signal) =>
    listEntities('Notification', { size: 1, filter: { is_read: false }, fields: ['id'], signal }),
  );
  const unreadCount = unread.data?.total ?? 0;
  const markPage = filtered || unreadCount > MAX_MARK_ALL;
  const rows = useMemo(() => list.data?.items ?? [], [list.data]);
  const groups = useMemo(() => groupNotifications(rows, grouping), [rows, grouping]);
  const shownIds = useMemo(
    () => groups.flatMap((g) => g.items.map(recordId)).filter(Boolean),
    [groups],
  );
  const total = list.data?.total ?? 0;
  const unreadIds = groups.flatMap((group) => group.unreadIds);
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const pastEnd = list.data !== undefined && page >= pageCount;
  const anyMarking = busyId !== null || markingAll || busyGroup !== null;

  useEffect(() => {
    if (pastEnd) setPage(pageCount - 1);
  }, [pastEnd, pageCount, setPage]);

  useEffect(() => {
    const want = focusAfterMark.current;
    if (!want || anyMarking) return;
    focusAfterMark.current = null;
    if (want.restore !== undefined) {
      if (want.restore?.isConnected) want.restore.focus();
      return;
    }
    const row =
      want.id === null
        ? undefined
        : Array.from(
            inboxRef.current?.querySelectorAll<HTMLElement>('[data-notification]') ?? [],
          ).find((el) => el.dataset['notification'] === want.id);
    const button =
      want.prefer === 'button' ? row?.querySelector<HTMLElement>('button:not(:disabled)') : null;
    (button ?? row ?? headingRef.current)?.focus();
  });

  const changeView = (next: View) => {
    setView(next, { push: true });
    setPage(0);
  };

  /** In the unread view marked rows leave, so focus moves on; in All they stay. */
  const focusAfter = (ids: readonly string[]): FocusAfterMark =>
    view === 'all'
      ? { id: ids[0] ?? null, prefer: 'row' }
      : { id: nextFocusId(shownIds, ids), prefer: 'button' };

  const reload = () => {
    list.reload();
    unread.reload();
  };

  const markGroup = async (key: string, ids: readonly string[]) => {
    const opener = focusedControl();
    setBusyGroup(key);
    try {
      await markNotificationsRead(ids);
      focusAfterMark.current = focusAfter(ids);
      toast.push(markedText(ids.length), 'success');
    } catch (err) {
      focusAfterMark.current = { id: null, prefer: 'button', restore: opener };
      toast.push(errorText(err, 'Could not mark them read.'), 'error');
    } finally {
      invalidateErpResources(NOTIFICATIONS_KEY);
      setBusyGroup(null);
    }
  };

  const markOne = async (id: string) => {
    setBusyId(id);
    try {
      await markNotificationRead(id);
      focusAfterMark.current = focusAfter([id]);
      announce('Notification marked read');
      invalidateErpResources(NOTIFICATIONS_KEY);
    } catch (err) {
      focusAfterMark.current = { id, prefer: 'button' };
      toast.push(errorText(err, 'Could not mark it read.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  // Following a notification's link reads it; the inbox catches up on return.
  const openOne = (record: ErpRecord) => {
    const id = recordId(record);
    if (!mayMark || !id || record['is_read'] === true) return;
    void markNotificationRead(id).then(
      () => invalidateErpResources(NOTIFICATIONS_KEY),
      (err) => toast.push(errorText(err, 'Could not mark it read.'), 'error'),
    );
  };

  const markAll = async () => {
    const opener = focusedControl();
    setMarkingAll(true);
    try {
      const count = await markAllNotificationsRead();
      focusAfterMark.current = { id: null, prefer: 'row' };
      toast.push(count === 0 ? 'Nothing was unread' : markedText(count), 'success');
    } catch (err) {
      focusAfterMark.current = { id: null, prefer: 'button', restore: opener };
      toast.push(errorText(err, 'Could not mark everything read.'), 'error');
    } finally {
      invalidateErpResources(NOTIFICATIONS_KEY);
      setMarkingAll(false);
    }
  };

  const groupList = (group: NotificationGroup) => (
    <ul className="m-0 divide-y divide-edge p-0" aria-label={`${group.title} notifications`}>
      {group.items.map((record, index) => (
        <NotificationRow
          key={recordId(record) || `row-${index}`}
          record={record}
          mayMark={mayMark}
          busy={busyId === record.id}
          marking={anyMarking}
          onMark={(id) => void markOne(id)}
          onOpen={() => openOne(record)}
          showAbout={grouping !== 'record'}
          showMessage={showPreviews}
        />
      ))}
    </ul>
  );

  return (
    <ErpPage
      size="small"
      icon={BellIcon}
      eyebrow="Collaboration"
      title="Notifications"
      description="Mentions, assignments, approvals and automation updates sent to you in this workspace."
      actions={
        <>
          <ButtonLink
            to={erpModulePath('collaboration', 'notification-preferences')}
            variant="quiet"
            icon={<SlidersHorizontalIcon className="size-3.5" />}
          >
            Preferences
          </ButtonLink>
          <RefreshButton
            loading={list.loading || unread.loading}
            onClick={reload}
            updatedAt={[list.updatedAt, unread.updatedAt]}
          />
          {mayMark && (
            <Btn
              variant="primary"
              icon={<CheckCheckIcon className="size-3.5" />}
              loading={markingAll}
              disabled={
                anyMarking ||
                (markPage
                  ? unreadIds.length === 0 ||
                    list.loading ||
                    Boolean(list.error) ||
                    query.trim() !== applied.trim()
                  : unreadCount === 0)
              }
              onClick={() => (markPage ? void markGroup('visible', unreadIds) : void markAll())}
            >
              {markPage
                ? `Mark ${formatCount(unreadIds.length)} on this page read`
                : 'Mark all read'}
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Find notifications"
          start={
            <>
              <SearchField
                label="Search notifications"
                placeholder="Title or message"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-56 max-w-full"
                slashFocus
              />
              <Segments
                label="Notification priority"
                options={[
                  { value: '', label: 'Any priority' },
                  { value: 'normal', label: 'Normal' },
                  { value: 'high', label: 'High' },
                  { value: 'urgent', label: 'Urgent' },
                  { value: 'critical', label: 'Critical' },
                ]}
                value={priority}
                onChange={setPriority}
              />
            </>
          }
          end={
            <Segments
              label="Notification order"
              options={[
                { value: '', label: 'Newest first' },
                { value: 'oldest', label: 'Oldest first' },
              ]}
              value={oldest}
              onChange={setOldest}
            />
          }
        />
        <ErpToolbar
          label="Inbox options"
          sticky
          start={
            <>
              <Segments<View>
                label="Notifications to show"
                options={[
                  {
                    value: 'unread',
                    label: 'Unread',
                    count: unread.data ? unreadCount : undefined,
                  },
                  { value: 'all', label: 'All' },
                ]}
                value={view}
                onChange={changeView}
              />
              <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                {list.data && !pastEnd && total > 0
                  ? `${formatCount(page * PAGE_SIZE + 1)}–${formatCount(page * PAGE_SIZE + rows.length)} of ${formatCount(total)}`
                  : ''}
              </p>
            </>
          }
          end={
            <>
              <ErpSwitch
                label="Message previews"
                checked={showPreviews}
                onChange={setShowPreviews}
              />
              <Segments<NotificationGrouping>
                label="Group notifications"
                options={NOTIFICATION_GROUPINGS}
                value={grouping}
                onChange={(next) => setGroupParam(next)}
              />
            </>
          }
        />

        <ErpStack as="section" ref={inboxRef} aria-labelledby={inboxHeading} className="min-w-0">
          <h2 id={inboxHeading} ref={headingRef} tabIndex={-1} className="sr-only">
            Your notifications
          </h2>
          {list.error &&
            (rows.length > 0 ? (
              <RefreshFailed
                quiet
                what="the latest notifications"
                error={list.error}
                onRetry={reload}
              />
            ) : (
              <LoadFailed
                title="Could not load your notifications"
                error={list.error}
                onRetry={reload}
              />
            ))}

          {!list.data || pastEnd ? (
            (list.loading || pastEnd) && (
              <ListSkeleton label="Loading notifications" rowClassName="h-16" />
            )
          ) : rows.length === 0 && list.error ? null : rows.length === 0 && filtered ? (
            <ErpEmpty
              icon={<BellOffIcon />}
              title="No matching notifications"
              action={
                <Btn
                  variant="ghost"
                  onClick={() => {
                    setQuery('');
                    setPriority('');
                  }}
                >
                  Clear filters
                </Btn>
              }
            />
          ) : rows.length === 0 && view === 'unread' ? (
            <ErpEmpty
              className="py-5"
              icon={<BellOffIcon />}
              title="You are all caught up"
              hint="New mentions, assignments and approvals appear here."
              action={
                <Btn variant="ghost" onClick={() => changeView('all')}>
                  Show all notifications
                </Btn>
              }
            />
          ) : rows.length === 0 ? (
            <EmptyStatePresentational
              icon={BellOffIcon}
              title="No notifications yet"
              description="When someone mentions you or a workflow needs you, it shows up here."
            >
              <ButtonLink
                to={erpModulePath('collaboration', 'notification-preferences')}
                variant="ghost"
                icon={<SlidersHorizontalIcon className="size-3.5" />}
              >
                Choose what reaches you
              </ButtonLink>
            </EmptyStatePresentational>
          ) : grouping === 'none' ? (
            groups.map((group) => <ErpSection key={group.key}>{groupList(group)}</ErpSection>)
          ) : (
            groups.map((group) => (
              <ErpSection
                key={group.key}
                id={`${grouping}-${group.key}`}
                remember={grouping === 'type'}
                resetKeys={[scope, page]}
                title={group.title}
                count={group.items.length}
                description={
                  [group.detail, group.unread > 0 ? `${formatCount(group.unread)} unread` : '']
                    .filter(Boolean)
                    .join(' · ') || undefined
                }
                {...(mayMark && group.unreadIds.length > 1
                  ? {
                      actions: (
                        <Btn
                          size="xs"
                          variant="quiet"
                          icon={<CheckCheckIcon className="size-3" />}
                          loading={busyGroup === group.key}
                          disabled={anyMarking}
                          onClick={() => void markGroup(group.key, group.unreadIds)}
                        >
                          Mark these read
                        </Btn>
                      ),
                    }
                  : {})}
              >
                {groupList(group)}
              </ErpSection>
            ))
          )}
        </ErpStack>

        {pageCount > 1 && (
          <Pager
            page={page}
            pageCount={pageCount}
            onPageChange={setPage}
            label="Notification pages"
            data-print="hide"
          />
        )}
      </ErpStack>
    </ErpPage>
  );
}
