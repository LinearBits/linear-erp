import {
  forwardRef,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type TextareaHTMLAttributes,
} from 'react';
import { Loader2Icon } from 'lucide-react';
import { chromeText, cn, RADIUS_SHELL, TextArea } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { searchMembers } from '../lib/members';
import {
  insertMention,
  memberOptions,
  mentionQueryAt,
  mentionsIn,
  type MemberOption,
  type Mention,
} from '../lib/mentions';

const RESULT_COUNT = 8;
const QUERY_DELAY_MS = 150;

type Pending = { readonly start: number; readonly query: string };

/**
 * A comment box where `@` looks up the company's members by name
 * (`listMentionableMembers`, open to anyone who may post comments; an email
 * shows only to someone who may read the user directory).
 * Arrow keys move through the list, Enter or Tab picks, Escape closes it.
 * Picking writes `@Their Name` into the text and adds them to `mentions`.
 * Without `enabled` (no right to post comments) it is a plain text box.
 */
export const MentionTextArea = forwardRef<
  HTMLTextAreaElement,
  Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, 'value' | 'onChange'> & {
    readonly value: string;
    readonly onValueChange: (value: string) => void;
    readonly mentions: readonly Mention[];
    readonly onMentionsChange: (mentions: Mention[]) => void;
    readonly enabled: boolean;
    /** Left out of the list: the person writing. */
    readonly excludeUserId?: string | undefined;
  }
>(function MentionTextArea(
  {
    value,
    onValueChange,
    mentions,
    onMentionsChange,
    enabled,
    excludeUserId = '',
    onKeyDown,
    onBlur,
    onSelect,
    ...textarea
  },
  outerRef,
) {
  const listId = useId();
  const statusId = useId();
  const innerRef = useRef<HTMLTextAreaElement | null>(null);
  const caretAfter = useRef<number | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(0);

  const setRef = useCallback(
    (node: HTMLTextAreaElement | null) => {
      innerRef.current = node;
      if (typeof outerRef === 'function') outerRef(node);
      else if (outerRef) outerRef.current = node;
    },
    [outerRef],
  );

  const open = enabled && pending !== null;
  const typed = pending?.query ?? '';
  useEffect(() => {
    if (!open) return undefined;
    const timer = window.setTimeout(() => setQuery(typed), QUERY_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [open, typed]);

  // One more than shown: the writer may be among them and is left out.
  const results = useErpResource(open ? `collaboration:mention-members:${query}` : null, (signal) =>
    searchMembers('listMentionableMembers', query, RESULT_COUNT + 1, signal),
  );
  const options = open ? memberOptions(results.data ?? [], excludeUserId, RESULT_COUNT) : [];
  const current = typed === query;
  const highlighted = Math.min(active, Math.max(options.length - 1, 0));

  useLayoutEffect(() => {
    const at = caretAfter.current;
    const node = innerRef.current;
    if (at === null || !node) return;
    caretAfter.current = null;
    node.focus();
    node.setSelectionRange(at, at);
  });

  useEffect(() => {
    if (open)
      document.getElementById(`${listId}-${highlighted}`)?.scrollIntoView?.({ block: 'nearest' });
  }, [open, highlighted, listId]);

  const track = (text: string, caret: number | null) => {
    const next = enabled && caret !== null ? mentionQueryAt(text, caret) : null;
    setPending((prev) =>
      prev?.start === next?.start && prev?.query === next?.query ? prev : next,
    );
    if (next?.query !== pending?.query) setActive(0);
  };

  const choose = (option: MemberOption | undefined) => {
    const node = innerRef.current;
    if (!option || !pending || !node) return;
    const { text, caret } = insertMention(value, pending.start, node.selectionStart, option.name);
    caretAfter.current = caret;
    onValueChange(text);
    onMentionsChange(mentionsIn(text, [...mentions, { user_id: option.id, name: option.name }]));
    setPending(null);
  };

  const keyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (open) {
      if (event.key === 'ArrowDown' && options.length > 0) {
        event.preventDefault();
        setActive((i) => Math.min(i + 1, options.length - 1));
        return;
      }
      if (event.key === 'ArrowUp' && options.length > 0) {
        event.preventDefault();
        setActive((i) => Math.max(i - 1, 0));
        return;
      }
      if ((event.key === 'Enter' || event.key === 'Tab') && current && options.length > 0) {
        event.preventDefault();
        choose(options[highlighted]);
        return;
      }
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        setPending(null);
        return;
      }
    }
    onKeyDown?.(event);
  };

  const status = !open
    ? ''
    : results.error
      ? 'Could not look up people. Keep typing to try again.'
      : (results.loading && options.length === 0) || !current
        ? 'Looking up people…'
        : options.length === 0
          ? typed
            ? `No one matches “${typed}”.`
            : 'No one to mention.'
          : '';

  return (
    <div className="flex flex-col gap-1">
      <TextArea
        {...textarea}
        ref={setRef}
        value={value}
        aria-autocomplete={enabled ? 'list' : undefined}
        aria-controls={open ? listId : undefined}
        aria-activedescendant={
          open && current && options[highlighted] ? `${listId}-${highlighted}` : undefined
        }
        aria-describedby={
          [textarea['aria-describedby'], open && status ? statusId : null]
            .filter(Boolean)
            .join(' ') || undefined
        }
        onChange={(e) => {
          onValueChange(e.target.value);
          track(e.target.value, e.target.selectionStart);
        }}
        onSelect={(e) => {
          track(e.currentTarget.value, e.currentTarget.selectionStart);
          onSelect?.(e);
        }}
        onBlur={(e) => {
          setPending(null);
          onBlur?.(e);
        }}
        onKeyDown={keyDown}
      />
      {open && (
        <div
          data-print="hide"
          className={cn('border border-edge bg-panel py-1 shadow-sm', RADIUS_SHELL)}
        >
          {status && (
            <p
              id={statusId}
              role="status"
              className={cn(chromeText.xs, 'flex items-center gap-2 px-3 py-1.5 text-ink3')}
            >
              {results.loading && !results.error && (
                <Loader2Icon
                  aria-hidden="true"
                  className="size-3.5 animate-spin motion-reduce:animate-none"
                />
              )}
              {status}
            </p>
          )}
          <ul id={listId} role="listbox" aria-label="People to mention">
            {options.map((option, index) => (
              <li
                key={option.id}
                id={`${listId}-${index}`}
                role="option"
                aria-selected={index === highlighted}
                className={cn(
                  chromeText.sm,
                  'flex cursor-pointer items-baseline gap-2 px-3 py-1.5',
                  index === highlighted ? 'bg-panel2 text-ink' : 'text-ink2 hover:bg-panel2',
                )}
                onMouseDown={(e) => e.preventDefault()}
                onMouseEnter={() => setActive(index)}
                onClick={() => choose(option)}
              >
                <span className="min-w-0 truncate font-medium">{option.name}</span>
                {option.email && (
                  <span className={cn(chromeText.xs, 'min-w-0 truncate text-ink3')}>
                    {option.email}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
});
