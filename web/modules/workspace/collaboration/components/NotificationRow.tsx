import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import { Timestamp } from '@erp/components/Timestamp';
import { recordId, text } from '../lib/records';
import { notificationHref, priorityTone } from '../lib/notifications';

/**
 * One notification: an unread dot, its title and priority, an optional
 * message preview, when and from whom it came, "Open" when it links to a
 * page (opening it marks it read), and "Mark read".
 */
export function NotificationRow({
  record,
  mayMark,
  busy,
  marking,
  onMark,
  onOpen,
  showAbout,
  showMessage,
}: {
  readonly record: ErpRecord;
  readonly mayMark: boolean;
  /** This row is being marked read. */
  readonly busy: boolean;
  /** Something on the page is being marked read. */
  readonly marking: boolean;
  readonly onMark: (id: string) => void;
  /** Its link was followed. */
  readonly onOpen?: ((id: string) => void) | undefined;
  /** Names the record it is about (left out when grouped by record). */
  readonly showAbout: boolean;
  readonly showMessage: boolean;
}) {
  const id = recordId(record);
  const isUnread = record['is_read'] !== true;
  const tone = priorityTone(record['priority']);
  const title = text(record, 'title') || 'Notification';
  const type = text(record, 'type');
  const about = text(record, 'entity_name') || humanize(text(record, 'entity_type'));
  const actor = text(record, 'actor_name');
  const message = showMessage ? text(record, 'message') : '';
  const received = formatDateTime(record['created_at']) !== '';
  const href = notificationHref(record);
  const details = [
    actor && `from ${actor}`,
    type && humanize(type),
    showAbout && about && `on ${about}`,
  ].filter(Boolean);
  return (
    <li
      data-notification={id || undefined}
      tabIndex={-1}
      className={cn(
        focusRing,
        'flex items-start gap-3 px-[var(--erp-panel-pad,0.75rem)] py-[var(--erp-cell-y,0.625rem)]',
        isUnread && 'bg-panelup',
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          'mt-1.5 size-2 shrink-0 rounded-full',
          isUnread ? 'bg-accent' : 'bg-transparent',
        )}
      />
      <div className="min-w-0 flex-1">
        <p
          className={cn(
            chromeText.sm,
            'flex flex-wrap items-center gap-1.5',
            isUnread ? 'font-semibold text-ink' : 'text-ink2',
          )}
        >
          <span className="min-w-0 break-words">{title}</span>
          {isUnread && <span className="sr-only">(unread)</span>}
          {tone && (
            <Chip tone={tone} icon={null}>
              {humanize(text(record, 'priority'))}
            </Chip>
          )}
        </p>
        {message && (
          <p className={cn(chromeText.sm, 'mt-0.5 break-words whitespace-pre-wrap text-ink2')}>
            {message}
          </p>
        )}
        <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
          <Timestamp value={record['created_at']} show="relative" />
          {details.length > 0 && `${received ? ' · ' : ''}${details.join(' · ')}`}
        </p>
      </div>
      {(href || (isUnread && mayMark && id)) && (
        <div className="flex shrink-0 items-center gap-1" data-print="hide">
          {href && (
            <ButtonLink to={href} size="xs" onClick={() => id && onOpen?.(id)}>
              Open
              <span className="sr-only">{`: ${title}`}</span>
            </ButtonLink>
          )}
          {isUnread && mayMark && id && (
            <Btn
              size="xs"
              variant="ghost"
              loading={busy}
              disabled={marking && !busy}
              onClick={() => onMark(id)}
            >
              Mark read
              <span className="sr-only">{`: ${title}`}</span>
            </Btn>
          )}
        </div>
      )}
    </li>
  );
}
