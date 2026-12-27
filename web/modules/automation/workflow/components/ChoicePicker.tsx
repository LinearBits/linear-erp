import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { ChevronDownIcon, XIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  INPUT_CLS,
  RADIUS_CTRL,
  RADIUS_SHELL,
} from '@linearbits/sdk/ui';
import { matchTerms } from '@erp/kit/termSearch';

export interface Choice {
  readonly value: string;
  readonly label: string;
  /** Choices of one group stand together, under its name. */
  readonly group?: string | undefined;
  /** Said beside the label: "app turned off". */
  readonly note?: string | undefined;
}

interface Row extends Choice {
  /** Text that is not on the list, taken as it was typed. */
  readonly typed?: boolean;
}

/** The choices a search finds, the ones whose own name matches first within each group. */
function found(choices: readonly Choice[], query: string): readonly Choice[] {
  if (!query.trim()) return choices;
  const matches = matchTerms(query);
  const named = choices.filter((choice) => matches(choice.label));
  const byName = new Set(named);
  return [
    ...named,
    ...choices.filter(
      (choice) => !byName.has(choice) && matches(choice.label, choice.group ?? '', choice.value),
    ),
  ];
}

interface Group {
  readonly name: string;
  readonly rows: readonly Row[];
  /** Where its first row stands in the whole list. */
  readonly start: number;
}

function grouped(rows: readonly Row[]): readonly Group[] {
  const byName = new Map<string, Row[]>();
  for (const row of rows) {
    const name = row.group ?? '';
    const list = byName.get(name);
    if (list) list.push(row);
    else byName.set(name, [row]);
  }
  let start = 0;
  return [...byName].map(([name, list]) => {
    const group = { name, rows: list, start };
    start += list.length;
    return group;
  });
}

const flat = (groups: readonly Group[]): readonly Row[] => groups.flatMap((group) => group.rows);

const typedAsIs = (text: string) => `Use “${text}”`;

/**
 * Picks one of many choices by searching their names. The field shows the
 * chosen name and opens the list under it; `onType` also takes a text that is
 * not on the list.
 */
export function ChoicePicker({
  label,
  value,
  choices,
  onChange,
  onType,
  typeLabel = typedAsIs,
  unknownLabel,
  placeholder = 'Search and choose',
  empty = 'Nothing matches',
  clearable = false,
  disabled = false,
  openAtOnce = false,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
  'aria-required': required,
}: {
  /** Names the field: the label around it also holds the list. */
  readonly label: string;
  readonly value: string;
  readonly choices: readonly Choice[];
  readonly onChange: (value: string) => void;
  readonly onType?: ((text: string) => void) | undefined;
  readonly typeLabel?: ((text: string) => string) | undefined;
  /** What a value that is not on the list reads as; the value itself without it. */
  readonly unknownLabel?: string | undefined;
  readonly placeholder?: string | undefined;
  readonly empty?: string | undefined;
  readonly clearable?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  /** Takes the focus, and so opens the list, when it appears: for a picker a button brings up. */
  readonly openAtOnce?: boolean | undefined;
  /** A surrounding `Field` passes these three. */
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
  readonly 'aria-required'?: boolean | undefined;
}) {
  const listId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [text, setText] = useState('');
  const [active, setActive] = useState(0);

  const groups = useMemo(() => {
    if (!open) return [];
    const typed = text.trim();
    const matches: readonly Row[] = found(choices, typed);
    const own: readonly Row[] =
      onType && typed && !matches.some((choice) => choice.value === typed)
        ? [{ value: typed, label: typeLabel(typed), typed: true }]
        : [];
    return grouped([...matches, ...own]);
  }, [choices, onType, open, text, typeLabel]);
  const rows = flat(groups);
  const chosen = choices.find((choice) => choice.value === value);

  useEffect(() => {
    if (openAtOnce) inputRef.current?.focus();
  }, [openAtOnce]);

  useEffect(() => {
    if (open)
      document.getElementById(`${listId}-${active}`)?.scrollIntoView?.({ block: 'nearest' });
  }, [active, listId, open]);

  const show = () => {
    if (disabled || open) return;
    setText('');
    setActive(
      Math.max(
        flat(grouped(choices)).findIndex((choice) => choice.value === value),
        0,
      ),
    );
    setOpen(true);
  };
  const choose = (row: Row | undefined) => {
    if (!row) return;
    setOpen(false);
    setText('');
    if (row.typed) onType?.(row.value);
    else if (row.value !== value) onChange(row.value);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    switch (event.key) {
      case 'ArrowDown':
      case 'ArrowUp':
        event.preventDefault();
        if (!open) show();
        else
          setActive((at) =>
            Math.min(Math.max(at + (event.key === 'ArrowDown' ? 1 : -1), 0), rows.length - 1),
          );
        break;
      case 'Enter':
        if (!open) return;
        event.preventDefault();
        choose(rows[active]);
        break;
      case 'Escape':
        if (!open) return;
        event.stopPropagation();
        setOpen(false);
        break;
      default:
    }
  };

  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="relative">
        <input
          ref={inputRef}
          type="text"
          role="combobox"
          autoComplete="off"
          spellCheck={false}
          aria-label={label}
          aria-expanded={open}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={open && rows[active] ? `${listId}-${active}` : undefined}
          aria-describedby={describedBy}
          aria-invalid={invalid || undefined}
          aria-required={required || undefined}
          disabled={disabled}
          className={cn(INPUT_CLS, 'pe-8 text-ellipsis')}
          value={open ? text : value ? (chosen?.label ?? unknownLabel ?? value) : ''}
          placeholder={open && chosen ? chosen.label : placeholder}
          onFocus={show}
          onMouseDown={show}
          onBlur={() => setOpen(false)}
          onChange={(event) => {
            setText(event.target.value);
            setActive(0);
            setOpen(true);
          }}
          onKeyDown={onKeyDown}
        />
        {clearable && value && !open && !disabled ? (
          <button
            tabIndex={0}
            type="button"
            aria-label={`Clear ${label.toLowerCase()}`}
            onClick={() => {
              onChange('');
              inputRef.current?.focus();
            }}
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'absolute end-1 top-1/2 grid size-6 -translate-y-1/2 place-items-center text-ink3 hover:bg-panel2 hover:text-ink',
            )}
          >
            <XIcon aria-hidden="true" className="size-3.5" />
          </button>
        ) : (
          <ChevronDownIcon
            aria-hidden="true"
            className="pointer-events-none absolute end-2 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
          />
        )}
      </div>
      {open && (
        <div
          id={listId}
          role="listbox"
          aria-label={label}
          className={cn(
            RADIUS_SHELL,
            'max-h-64 overflow-y-auto border border-edge bg-panel py-1 shadow-md',
          )}
        >
          {rows.length === 0 && (
            <p role="status" className={cn(chromeText.xs, 'px-3 py-2 text-ink3')}>
              {empty}
            </p>
          )}
          {groups.map((group) => (
            <div key={group.name}>
              {group.name && (
                <p
                  aria-hidden="true"
                  className={cn(
                    chromeText.xs,
                    'px-3 pb-0.5 font-medium text-ink3',
                    group.start > 0 ? 'pt-2' : 'pt-1',
                  )}
                >
                  {group.name}
                </p>
              )}
              <ul role="group" aria-label={group.name || undefined}>
                {group.rows.map((row, at) => (
                  <li
                    key={row.typed ? `typed:${row.value}` : row.value}
                    id={`${listId}-${group.start + at}`}
                    role="option"
                    aria-selected={row.value === value}
                    onMouseDown={(event) => event.preventDefault()}
                    onMouseEnter={() => setActive(group.start + at)}
                    onClick={() => choose(row)}
                    className={cn(
                      chromeText.sm,
                      'flex cursor-pointer items-baseline gap-2 px-3 py-1.5',
                      group.start + at === active ? 'bg-panel2 text-ink' : 'text-ink2',
                      row.value === value && 'font-medium text-ink',
                    )}
                  >
                    <span className="min-w-0 wrap-anywhere">{row.label}</span>
                    {row.note && (
                      <span className={cn(chromeText.xs, 'ms-auto shrink-0 text-ink3')}>
                        {row.note}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
