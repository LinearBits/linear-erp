import { useEffect, useRef, useState } from 'react';
import {
  BellIcon,
  BellOffIcon,
  MailIcon,
  MessageSquareIcon,
  SlidersHorizontalIcon,
  WalletIcon,
  WorkflowIcon,
  type LucideIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpSession } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  dndActive,
  DND_HOURS,
  dndUntilLabel,
  isRowOn,
  NOTIFICATION_CATEGORIES,
  NOTIFICATION_CHANNELS,
  readPrefs,
  withDnd,
  withRows,
  type NotificationChannel,
  type NotificationPrefs,
} from '../lib/notificationPrefs';
import { errorText } from '../lib/records';

const ME_PATH = '/api/v1/auth/me';

const CATEGORY_ICONS: Readonly<Record<string, LucideIcon>> = {
  workflows: WorkflowIcon,
  team: MessageSquareIcon,
  pay: WalletIcon,
};

const ALL_ROWS = NOTIFICATION_CATEGORIES.flatMap((c) => c.rows);
const DEFAULT_CHANNEL = NOTIFICATION_CHANNELS[0]!;
const CHANNEL_IDS = NOTIFICATION_CHANNELS.map((c) => c.id);

/**
 * `/erp/collaboration/notification-preferences` (linear-erp
 * `NotificationPreferences`): which notifications reach you in the app and by
 * email, and Do not disturb for emails. Saved on your account at once.
 */
export default function NotificationPreferencesPage() {
  const session = useErpSession();
  return <Preferences key={session.status === 'ready' ? session.epoch : session.status} />;
}

function Preferences() {
  const toast = useToast();
  const me = useReviewResource('auth:me:notification-preferences', async (signal) =>
    unwrapData<Record<string, unknown>>(await erpRequest(ME_PATH, { signal })),
  );
  const [prefs, setPrefs] = useState<NotificationPrefs | null>(null);
  const [channel, setChannel] = useQueryParam<NotificationChannel>('channel', DEFAULT_CHANNEL.id, {
    allowed: CHANNEL_IDS,
  });
  const inFlight = useRef(false);
  const [saving, setSaving] = useState(false);
  const [hours, setHours] = useState(DND_HOURS);
  const [filter, setFilter] = useState('');
  const [now, setNow] = useState(Date.now);
  const error = me.lastError ?? me.error;
  const blocked = Boolean(error || me.loading || saving);

  const raw = me.data?.['notification_preferences'];
  const loaded = Boolean(me.data);
  useEffect(() => {
    // While a save runs, a re-read must not undo the switch being saved.
    if (inFlight.current || !loaded) return;
    setPrefs(readPrefs(raw));
  }, [raw, loaded]);

  useEffect(() => {
    const until = Date.parse(prefs?.dnd?.until ?? '');
    if (!prefs?.dnd?.enabled || !Number.isFinite(until) || until <= now) return;
    const timer = setTimeout(() => setNow(Date.now()), Math.min(2_147_483_647, until - Date.now()));
    return () => clearTimeout(timer);
  }, [prefs?.dnd, now]);

  /** The server replaces the whole object, so only one write may be in flight. */
  const persist = async (next: NotificationPrefs, saved: string) => {
    if (blocked || inFlight.current || !me.data) return;
    const previous = prefs;
    inFlight.current = true;
    setSaving(true);
    setNow(Date.now());
    setPrefs(next);
    try {
      await erpRequest(ME_PATH, { method: 'PATCH', body: { notification_preferences: next } });
      invalidateErpResources('auth:me:notification-preferences');
      toast.push(saved, 'success');
    } catch (err) {
      setPrefs(previous);
      toast.push(errorText(err, 'Could not save the preference.'), 'error');
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
  };

  const dndOn = prefs ? dndActive(prefs.dnd, now) : false;
  const dndUntil = dndOn && prefs?.dnd?.until ? dndUntilLabel(prefs.dnd.until) : '';
  const activeChannel = NOTIFICATION_CHANNELS.find((c) => c.id === channel) ?? DEFAULT_CHANNEL;
  const onCount = prefs ? ALL_ROWS.filter((row) => isRowOn(prefs, channel, row)).length : 0;
  const visible = (row: (typeof ALL_ROWS)[number]) =>
    !filter || Boolean(prefs && isRowOn(prefs, channel, row)) === (filter === 'on');
  const visibleCount = ALL_ROWS.filter(visible).length;

  return (
    <ErpPage
      size="small"
      icon={SlidersHorizontalIcon}
      eyebrow="Collaboration"
      title="Notification preferences"
      description="Choose what reaches you in the app and by email. Each switch saves at once."
      actions={
        <ButtonLink
          to={erpModulePath('collaboration', 'notifications')}
          icon={<BellIcon className="size-3.5" />}
        >
          Inbox
        </ButtonLink>
      }
    >
      {!prefs || !me.data ? (
        error ? (
          <LoadFailed title="Could not load your preferences" error={error} onRetry={me.reload} />
        ) : (
          <ErpStack role="status" aria-label="Loading preferences">
            <Skeleton className="h-16 w-full" />
            <ErpGrid min="22rem" fit>
              {NOTIFICATION_CATEGORIES.map((category) => (
                <Skeleton key={category.id} className="h-40 w-full" />
              ))}
            </ErpGrid>
          </ErpStack>
        )
      ) : (
        <ErpStack>
          {error && (
            <LoadFailed
              title="Could not refresh your preferences"
              error={error}
              onRetry={me.reload}
            />
          )}
          {saving && (
            <p role="status" className={cn(chromeText.sm, 'text-ink3')}>
              Saving preferences…
            </p>
          )}
          <section
            aria-label="Do not disturb"
            className={cn(
              'flex flex-wrap items-center gap-3 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]',
              dndOn ? 'border-warn/40 bg-warnbg' : 'border-edge bg-panel',
            )}
          >
            <span
              aria-hidden="true"
              className={cn(
                'grid size-9 shrink-0 place-items-center rounded-[var(--radius)]',
                dndOn
                  ? 'bg-warn text-warn-foreground'
                  : 'bg-[var(--eh-soft,var(--panel2))] text-[var(--eh-ink,var(--accent))]',
              )}
            >
              <BellOffIcon className="size-4" />
            </span>
            <ErpSwitch
              className="min-w-0 flex-1 items-center"
              label={<span className="font-semibold">Do not disturb</span>}
              hint={
                dndUntil
                  ? `No emails until ${dndUntil}. Notifications still arrive in the app.`
                  : `Holds back notification emails for ${hours} ${hours === 1 ? 'hour' : 'hours'}. Notifications still arrive in the app.`
              }
              checked={dndOn}
              disabled={blocked}
              onChange={(on) =>
                void persist(
                  withDnd(prefs, on, Date.now(), hours),
                  on ? 'Notification emails paused' : 'Notification emails resumed',
                )
              }
            />
            {!dndOn && (
              <select
                aria-label="Pause emails for"
                disabled={blocked}
                className={cn(INPUT_CLS, 'erp-select max-w-full')}
                value={hours}
                onChange={(e) => setHours(Number(e.target.value))}
              >
                <option value={1}>1 hour</option>
                <option value={4}>4 hours</option>
                <option value={DND_HOURS}>8 hours</option>
                <option value={24}>24 hours</option>
              </select>
            )}
          </section>

          <ErpToolbar
            label="Preference options"
            start={
              <>
                <Segments
                  label="Channel"
                  options={NOTIFICATION_CHANNELS.map((c) => ({ value: c.id, label: c.label }))}
                  value={channel}
                  onChange={(next) => setChannel(next, { push: true })}
                />
                <select
                  aria-label="Show notification types"
                  className={cn(INPUT_CLS, 'erp-select max-w-full')}
                  value={filter}
                  onChange={(event) => setFilter(event.target.value)}
                >
                  <option value="">All types</option>
                  <option value="on">On only</option>
                  <option value="off">Off only</option>
                </select>
                <p
                  className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3')}
                  aria-live="polite"
                >
                  {channel === 'email' ? (
                    <MailIcon aria-hidden="true" className="size-3.5" />
                  ) : (
                    <BellIcon aria-hidden="true" className="size-3.5" />
                  )}
                  {`${activeChannel.description} ${formatCount(onCount)} of ${formatCount(ALL_ROWS.length)} on.`}
                </p>
              </>
            }
            end={
              <Btn
                variant="quiet"
                disabled={blocked}
                onClick={() =>
                  void persist(
                    withRows(prefs, channel, ALL_ROWS, onCount === 0),
                    'Channel preferences updated',
                  )
                }
              >
                {onCount === 0 ? 'Turn on all' : 'Turn off all'} {activeChannel.label.toLowerCase()}
              </Btn>
            }
          />
          {visibleCount === 0 && (
            <Btn variant="quiet" onClick={() => setFilter('')}>
              No matching types. Show all
            </Btn>
          )}

          <ErpGrid min="22rem" fit align="start">
            {NOTIFICATION_CATEGORIES.map((category) => {
              const shown = category.rows.filter(visible);
              if (shown.length === 0) return null;
              const rowsOn = category.rows.filter((row) => isRowOn(prefs, channel, row)).length;
              const allOn = rowsOn === category.rows.length;
              return (
                <ErpSection
                  key={category.id}
                  title={category.label}
                  landmark
                  icon={CATEGORY_ICONS[category.id] ?? BellIcon}
                  description={`${formatCount(rowsOn)} of ${formatCount(category.rows.length)} on`}
                  actions={
                    !filter && (
                      <ErpSwitch
                        label="All"
                        accessibleLabel={`All ${category.label.toLowerCase()} by ${activeChannel.label.toLowerCase()}`}
                        checked={allOn}
                        disabled={blocked}
                        onChange={(on) =>
                          void persist(
                            withRows(prefs, channel, category.rows, on),
                            'Preferences updated',
                          )
                        }
                      />
                    )
                  }
                >
                  <ul className="m-0 divide-y divide-edge p-0">
                    {shown.map((row) => {
                      const on = isRowOn(prefs, channel, row);
                      return (
                        <li
                          key={row.id}
                          className="px-[var(--erp-panel-pad,0.75rem)] py-[var(--erp-cell-y,0.5rem)]"
                        >
                          <ErpSwitch
                            className="items-center"
                            label={row.label}
                            hint={row.description}
                            checked={on}
                            disabled={blocked}
                            onChange={() =>
                              void persist(withRows(prefs, channel, [row], !on), 'Preference saved')
                            }
                          />
                        </li>
                      );
                    })}
                  </ul>
                </ErpSection>
              );
            })}
          </ErpGrid>
        </ErpStack>
      )}
    </ErpPage>
  );
}
