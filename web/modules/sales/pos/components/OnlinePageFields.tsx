import { useState } from 'react';
import {
  ExternalLinkIcon,
  Link2Icon,
  PlusIcon,
  QrCodeIcon,
  RefreshCcwIcon,
  XIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { QrSvg } from '@erp/components/QrSvg';
import { SearchField } from '@erp/components/HubParts';
import { ErpSwitch } from '@erp/components/PageKit';
import { firstHours, WEEK, type OpeningHours } from '../lib/openingHours';

/** The address of a page the company opens to its customers, and how to replace it. */
export function PublicPageLink({
  url,
  live,
  copyLabel,
  onReplace,
}: {
  /** Empty until the page was saved once. */
  readonly url: string;
  /** The page is open, so its link leads somewhere. */
  readonly live: boolean;
  readonly copyLabel: string;
  /** Absent for who may not change the page. */
  readonly onReplace?: (() => void) | undefined;
}) {
  const [showQr, setShowQr] = useState(false);
  if (!url)
    return (
      <p className={cn(chromeText.sm, 'm-0 inline-flex items-center gap-1.5 text-ink3')}>
        <Link2Icon aria-hidden="true" className="size-3.5" />
        The page gets its link when you save it.
      </p>
    );
  return (
    <div className="flex flex-wrap items-center gap-2">
      <code className={cn(chromeText.sm, 'min-w-0 break-all text-ink')}>{url}</code>
      <CopyButton value={url} label={copyLabel} text="Copy" />
      {live && (
        <>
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
          <Btn
            size="xs"
            variant="quiet"
            aria-expanded={showQr}
            icon={<QrCodeIcon className="size-3.5" />}
            onClick={() => setShowQr(!showQr)}
          >
            {showQr ? 'Hide QR code' : 'Show QR code'}
          </Btn>
          {showQr && (
            <div className="basis-full">
              <div className="inline-block rounded bg-white p-5">
                <QrSvg value={url} size={192} label="Guest ordering QR code" />
              </div>
            </div>
          )}
        </>
      )}
      {onReplace && (
        <Btn
          size="xs"
          variant="quiet"
          icon={<RefreshCcwIcon aria-hidden="true" className="size-3" />}
          onClick={onReplace}
        >
          New link
        </Btn>
      )}
    </div>
  );
}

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
                    // A clock field has no 24:00: closing at midnight is the end of the day.
                    value={range.to === '24:00' ? '00:00' : range.to}
                    onChange={(e) =>
                      replace(range, {
                        ...range,
                        to: e.target.value === '00:00' ? '24:00' : e.target.value,
                      })
                    }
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
              {ranges.length > 0 &&
                !disabled &&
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
  onChange,
}: {
  readonly legend: string;
  readonly options: readonly Choice[];
  readonly value: readonly string[];
  readonly disabled: boolean;
  readonly onChange: (next: readonly string[]) => void;
}) {
  const known = new Set(options.map((o) => o.id));
  const [filter, setFilter] = useState('');
  const term = filter.trim().toLowerCase();
  const shown = options.filter((option) => option.label.toLowerCase().includes(term));
  const gone = value
    .filter((id) => !known.has(id))
    .map((id) => ({ id, label: 'No longer available', note: 'Untick it to save' }));
  return (
    <fieldset className="m-0 min-w-0 border-0 p-0" disabled={disabled}>
      <legend className="sr-only">{legend}</legend>
      {options.length > 1 && (
        <SearchField
          label="Search categories"
          value={filter}
          onChange={setFilter}
          onClear={() => setFilter('')}
          placeholder="Find a category"
          className="mb-2 w-full max-w-xs"
        />
      )}
      {term && !shown.length && (
        <p className={cn(chromeText.sm, 'text-ink3')}>No matching categories</p>
      )}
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
