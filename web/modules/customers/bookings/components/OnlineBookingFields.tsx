import { useState } from 'react';
import { ArrowDownIcon, ArrowUpIcon, PlusIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';
import { ErpSwitch } from '@erp/components/PageKit';
import { SearchField } from '@erp/components/HubParts';
import { firstHours, WEEK, type OpeningHours } from '../lib/onlineBooking';

const MAX_RANGES = 4;

/** The company's opening hours, a row per weekday with one range or more. */
export function OpeningHoursField({
  value,
  disabled,
  onChange,
}: {
  readonly value: readonly OpeningHours[];
  readonly disabled: boolean;
  readonly onChange: (next: readonly OpeningHours[]) => void;
}) {
  const replace = (old: OpeningHours, next: OpeningHours) =>
    onChange(value.map((h) => (h === old ? next : h)));
  return (
    <ul className="m-0 flex list-none flex-col divide-y divide-edge/60 p-0">
      {WEEK.map(({ day, label }) => {
        const ranges = value.filter((h) => h.day === day);
        return (
          <li key={day} className="flex flex-wrap items-start gap-x-4 gap-y-2 py-2">
            <div className="w-40 pt-1">
              <ErpSwitch
                label={label}
                checked={ranges.length > 0}
                disabled={disabled}
                onChange={(on) =>
                  onChange(
                    on ? [...value, firstHours(value, day)] : value.filter((h) => h.day !== day),
                  )
                }
              />
            </div>
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              {ranges.length === 0 && (
                <span className={cn(chromeText.sm, 'pt-1 text-ink3')}>Closed</span>
              )}
              {ranges.map((range, index) => (
                <div key={index} className="flex flex-wrap items-center gap-1.5">
                  <TextInput
                    type="time"
                    aria-label={`${label} opens${ranges.length > 1 ? ` (${index + 1})` : ''}`}
                    className="w-32"
                    disabled={disabled}
                    value={range.from}
                    onChange={(e) => replace(range, { ...range, from: e.target.value })}
                  />
                  <span className={cn(chromeText.sm, 'text-ink3')}>to</span>
                  <TextInput
                    type="time"
                    aria-label={`${label} closes${ranges.length > 1 ? ` (${index + 1})` : ''}`}
                    className="w-32"
                    disabled={disabled}
                    value={range.to}
                    onChange={(e) => replace(range, { ...range, to: e.target.value })}
                  />
                  {ranges.length > 1 && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      disabled={disabled}
                      aria-label={`Remove ${label} ${range.from} to ${range.to}`}
                      icon={<XIcon aria-hidden="true" className="size-3.5" />}
                      onClick={() => onChange(value.filter((h) => h !== range))}
                    >
                      Remove
                    </Btn>
                  )}
                  {index === ranges.length - 1 &&
                    ranges.length < MAX_RANGES &&
                    range.to !== '24:00' && (
                      <Btn
                        size="xs"
                        variant="quiet"
                        disabled={disabled}
                        aria-label={`Add another opening time on ${label}`}
                        icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
                        onClick={() => onChange([...value, { day, from: range.to, to: '' }])}
                      >
                        Add
                      </Btn>
                    )}
                </div>
              ))}
              {!disabled &&
                ranges.length > 0 &&
                WEEK.some((other) => !value.some((h) => h.day === other.day)) && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    className="self-start"
                    onClick={() => {
                      const closed = WEEK.filter(
                        (other) => !value.some((h) => h.day === other.day),
                      );
                      onChange([
                        ...value,
                        ...closed.flatMap((other) =>
                          ranges.map((range) => ({ ...range, day: other.day })),
                        ),
                      ]);
                    }}
                  >
                    {`Copy ${label} to closed days`}
                  </Btn>
                )}
            </div>
          </li>
        );
      })}
    </ul>
  );
}

export interface Choice {
  readonly id: string;
  readonly label: string;
  readonly note?: string | undefined;
}

/** A list of records to tick. A ticked one that is no longer offered stays, to be unticked. */
export function ChoiceList({
  legend,
  options,
  value,
  disabled,
  ordered = false,
  onChange,
}: {
  readonly legend: string;
  readonly options: readonly Choice[];
  readonly value: readonly string[];
  readonly disabled: boolean;
  readonly ordered?: boolean;
  readonly onChange: (next: readonly string[]) => void;
}) {
  const known = new Set(options.map((o) => o.id));
  const [query, setQuery] = useState('');
  const term = query.trim().toLowerCase();
  const shown = options.filter((option) => option.label.toLowerCase().includes(term));
  const move = (index: number, offset: number) => {
    const next = [...value];
    const id = next.splice(index, 1)[0];
    if (!id) return;
    next.splice(index + offset, 0, id);
    onChange(next);
  };
  const gone = value
    .filter((id) => !known.has(id))
    .map((id) => ({ id, label: 'No longer available', note: 'Untick it to save' }));
  return (
    <fieldset className="m-0 min-w-0 border-0 p-0" disabled={disabled}>
      <legend className="sr-only">{legend}</legend>
      {ordered && value.length > 0 && (
        <ol aria-label="Booking priority" className="mb-3 flex flex-col gap-1">
          {value.map((id, index) => {
            const label = options.find((option) => option.id === id)?.label ?? 'Unavailable';
            return (
              <li key={id} className="flex items-center gap-2">
                <span className={cn(chromeText.sm, 'flex-1 text-ink')}>
                  {index + 1}. {label}
                </span>
                {!disabled && (
                  <>
                    <Btn
                      variant="quiet"
                      size="xs"
                      aria-label={`Move ${label} up`}
                      disabled={index === 0}
                      icon={<ArrowUpIcon className="size-3.5" />}
                      onClick={() => move(index, -1)}
                    />
                    <Btn
                      variant="quiet"
                      size="xs"
                      aria-label={`Move ${label} down`}
                      disabled={index === value.length - 1}
                      icon={<ArrowDownIcon className="size-3.5" />}
                      onClick={() => move(index, 1)}
                    />
                  </>
                )}
              </li>
            );
          })}
        </ol>
      )}
      {options.length > 1 && !disabled && (
        <SearchField
          label={ordered ? 'Search staff' : 'Search services'}
          placeholder={ordered ? 'Find an employee' : 'Find a service'}
          value={query}
          onChange={setQuery}
          onClear={() => setQuery('')}
          className="mb-2 w-56 max-w-full"
        />
      )}
      {term && !shown.length && <p className={cn(chromeText.sm, 'text-ink3')}>No matches</p>}
      <div className="grid gap-x-4 sm:grid-cols-2">
        {[...shown, ...gone].map((option: Choice) => (
          <label
            key={option.id}
            className={cn(
              chromeText.sm,
              'flex min-h-8 min-w-0 items-center gap-2 text-ink pointer-coarse:min-h-11',
            )}
          >
            <input
              type="checkbox"
              checked={value.includes(option.id)}
              onChange={(e) =>
                onChange(
                  e.target.checked
                    ? [...value, option.id]
                    : value.filter((other) => other !== option.id),
                )
              }
            />
            <span className="min-w-0 break-words">{option.label}</span>
            {option.note && (
              <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>{option.note}</span>
            )}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
