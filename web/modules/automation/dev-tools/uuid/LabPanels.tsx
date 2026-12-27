import { useMemo } from 'react';
import {
  CalculatorIcon,
  CheckIcon,
  CopyIcon,
  DicesIcon,
  DnaIcon,
  FlaskConicalIcon,
  ListChecksIcon,
} from 'lucide-react';
import { showingOf } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { PanelShell, SIDEBAR_BUTTON, SIDEBAR_FIELD as FIELD } from '../shared/SidebarShell';
import {
  collisionProbability,
  countForProbability,
  formatBigCount,
  formatProbability,
  validateBatch,
} from './sidebar-tools';
import { NAMESPACES, uuidV3, uuidV5 } from './uuid-core';

// Random bits behind each id flavor, for the collision calculator.
const COLLISION_SPACES = [
  { id: 'v4', label: 'UUID v4 — 122 random bits', bits: 122 },
  { id: 'v7', label: 'UUID v7 — 74 random bits / ms', bits: 74 },
  { id: 'ulid', label: 'ULID — 80 random bits / ms', bits: 80 },
  { id: 'nano21', label: 'Nano ID (21) — 126 bits', bits: 126 },
  { id: 'hex16', label: 'Hex token (16 bytes) — 128 bits', bits: 128 },
];

const ICON_BUTTON =
  'grid size-6 place-items-center rounded-md text-ink3 transition hover:text-[var(--eh-ink)]';
const NUMBER_LABEL = 'text-[12px] font-bold uppercase tracking-[.06em] text-ink3';

interface CopyProps {
  readonly copied: string | null;
  readonly onCopy: (value: string, id: string) => void;
  readonly onClose: () => void;
}

/** Paste identifiers, one per line: each is validated, canonicalised and checked for duplicates. */
export function ValidatorPanel({
  input,
  onInputChange,
  copied,
  onCopy,
  onClose,
}: CopyProps & {
  readonly input: string;
  readonly onInputChange: (input: string) => void;
}) {
  const results = useMemo(() => validateBatch(input), [input]);
  const stats = useMemo(() => {
    const valid = results.filter((entry) => entry.valid).length;
    const duplicates = results.filter((entry) => entry.duplicate).length;
    return { total: results.length, valid, invalid: results.length - valid, duplicates };
  }, [results]);
  const copyReport = () => {
    const rows = [
      'input,valid,canonical,version,duplicate',
      ...results.map(
        (entry) =>
          `"${entry.input.replace(/"/g, '""')}",${entry.valid},${entry.canonical ?? ''},${entry.versionLabel ?? ''},${entry.duplicate}`,
      ),
    ];
    onCopy(rows.join('\n'), 'batch-csv');
  };
  return (
    <PanelShell title="Batch validator" icon={ListChecksIcon} onClose={onClose}>
      <textarea
        className={`${FIELD} h-24 resize-none py-2 font-mono text-[12px]`}
        value={input}
        onChange={(event) => onInputChange(event.target.value)}
        placeholder={
          'Paste UUIDs, one per line\n550e8400-e29b-41d4-a716-446655440000\n{B3B1C1C0-5E6F-4A2D-9C3E-7F8A9B0C1D2E}'
        }
        aria-label="UUIDs to validate, one per line"
        autoCapitalize="off"
        spellCheck={false}
      />
      <div className="mt-2 flex items-center justify-between">
        <span className="text-[12px] text-ink3">
          {stats.total
            ? `${stats.valid} valid · ${stats.invalid} invalid · ${stats.duplicates} dup`
            : '0 lines'}
        </span>
        <button
          tabIndex={!results.length ? -1 : 0}
          className={SIDEBAR_BUTTON}
          type="button"
          onClick={copyReport}
          disabled={!results.length}
        >
          {copied === 'batch-csv' ? <CheckIcon size={13} /> : <CopyIcon size={13} />} Copy report
        </button>
      </div>
      <ul className="mt-2 grid max-h-[260px] gap-1 overflow-y-auto">
        {results.map((entry, index) => (
          <li
            key={index}
            className={`rounded-lg border px-2 py-1.5 font-mono text-[12px] ${entry.valid ? 'border-edge' : 'border-bad/40 text-bad'}`}
          >
            <div className="truncate text-ink3">{entry.input}</div>
            <div className="flex items-center justify-between gap-2">
              <span className="truncate">{entry.valid ? entry.canonical : 'not a UUID'}</span>
              {entry.valid && (
                <span
                  className={`shrink-0 rounded-full px-1.5 text-[12px] font-bold ${entry.duplicate ? 'bg-warnbg text-warn' : 'bg-goodbg text-good'}`}
                >
                  {entry.duplicate ? 'dup' : entry.versionLabel}
                </span>
              )}
            </div>
          </li>
        ))}
      </ul>
    </PanelShell>
  );
}

/** Derive deterministic v3/v5 identifiers for many names under one namespace. */
export function NamespaceLabPanel({
  version,
  onVersionChange,
  namespace,
  onNamespaceChange,
  names,
  onNamesChange,
  onAdopt,
  copied,
  onCopy,
  onClose,
}: CopyProps & {
  readonly version: 'v3' | 'v5';
  readonly onVersionChange: (version: 'v3' | 'v5') => void;
  readonly namespace: string;
  readonly onNamespaceChange: (namespace: string) => void;
  readonly names: string;
  readonly onNamesChange: (names: string) => void;
  readonly onAdopt: (uuid: string) => void;
}) {
  const { results, total } = useMemo(() => {
    const derive = version === 'v3' ? uuidV3 : uuidV5;
    const lines = names
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
    return {
      total: lines.length,
      results: lines.slice(0, 100).map((name) => ({ name, uuid: derive(namespace, name) })),
    };
  }, [version, namespace, names]);
  const copyCsv = () => {
    const rows = [
      'name,uuid',
      ...results.map((entry) => `"${entry.name.replace(/"/g, '""')}",${entry.uuid ?? ''}`),
    ];
    onCopy(rows.join('\n'), 'lab-csv');
  };
  return (
    <PanelShell title="Namespace lab" icon={FlaskConicalIcon} onClose={onClose}>
      <p className="text-[12px] text-ink3">
        Derive deterministic v3/v5 identifiers for many names at once — same inputs always give the
        same UUIDs.
      </p>
      <div className="mt-2 flex items-center gap-1.5">
        {(['v3', 'v5'] as const).map((entry) => (
          <button
            tabIndex={0}
            key={entry}
            type="button"
            className={`flex-1 rounded-lg border px-2 py-1.5 text-[12px] font-bold transition ${version === entry ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]' : 'border-edge bg-panel2 text-ink3'}`}
            aria-pressed={version === entry}
            onClick={() => onVersionChange(entry)}
          >
            {entry} · {entry === 'v3' ? 'MD5' : 'SHA-1'}
          </button>
        ))}
      </div>
      <select
        className={`${FIELD} mt-2 cursor-pointer`}
        value={namespace}
        onChange={(event) => onNamespaceChange(event.target.value)}
        aria-label="Namespace"
      >
        {NAMESPACES.map((entry) => (
          <option key={entry.id} value={entry.uuid}>
            {entry.label} — {entry.uuid.slice(0, 8)}…
          </option>
        ))}
      </select>
      <textarea
        className={`${FIELD} mt-2 h-20 resize-none py-2 font-mono text-[12px]`}
        value={names}
        onChange={(event) => onNamesChange(event.target.value)}
        placeholder={'One name per line\nexample.com'}
        aria-label="Names, one per line"
        autoCapitalize="off"
        spellCheck={false}
      />
      <div className="mt-2 flex items-center justify-between">
        <span className="text-[12px] text-ink3">{showingOf(results.length, total, 'name')}</span>
        <button
          tabIndex={!results.length ? -1 : 0}
          className={SIDEBAR_BUTTON}
          type="button"
          onClick={copyCsv}
          disabled={!results.length}
        >
          {copied === 'lab-csv' ? <CheckIcon size={13} /> : <CopyIcon size={13} />} Copy as CSV
        </button>
      </div>
      <ul className="mt-2 grid max-h-[190px] gap-1 overflow-y-auto">
        {results.map((entry, index) => (
          <li
            key={index}
            className="rounded-lg border border-edge px-2 py-1.5 font-mono text-[12px]"
          >
            <div className="truncate text-ink3">{entry.name}</div>
            <button
              tabIndex={0}
              className="block w-full truncate text-start transition hover:text-[var(--eh-ink)]"
              type="button"
              onClick={() => entry.uuid && onAdopt(entry.uuid)}
              title="Send to the board"
            >
              {entry.uuid ?? 'invalid namespace'}
            </button>
          </li>
        ))}
      </ul>
    </PanelShell>
  );
}

/** Birthday-bound odds of a duplicate at a minting rate, per identifier flavour. */
export function CollisionPanel({
  space,
  onSpaceChange,
  rate,
  onRateChange,
  years,
  onYearsChange,
  onClose,
}: {
  readonly space: string;
  readonly onSpaceChange: (space: string) => void;
  readonly rate: string;
  readonly onRateChange: (rate: string) => void;
  readonly years: string;
  readonly onYearsChange: (years: string) => void;
  readonly onClose: () => void;
}) {
  const bits = COLLISION_SPACES.find((entry) => entry.id === space)?.bits ?? 122;
  const result = useMemo(() => {
    const perSecond = Number(rate);
    const span = Number(years);
    if (!Number.isFinite(perSecond) || !Number.isFinite(span) || perSecond <= 0 || span <= 0)
      return null;
    const total = perSecond * span * 31557600;
    return {
      total,
      probability: collisionProbability(total, bits),
      onePercent: countForProbability(0.01, bits),
      fiftyPercent: countForProbability(0.5, bits),
    };
  }, [rate, years, bits]);
  return (
    <PanelShell title="Collision odds" icon={CalculatorIcon} onClose={onClose}>
      <p className="text-[12px] text-ink3">
        Birthday-bound estimate: how likely is at least one duplicate at your minting rate?
      </p>
      <select
        className={`${FIELD} mt-2 cursor-pointer`}
        value={space}
        onChange={(event) => onSpaceChange(event.target.value)}
        aria-label="Identifier flavor"
      >
        {COLLISION_SPACES.map((entry) => (
          <option key={entry.id} value={entry.id}>
            {entry.label}
          </option>
        ))}
      </select>
      <div className="mt-2 grid grid-cols-2 gap-2">
        <label className={NUMBER_LABEL}>
          IDs / second
          <input
            className={`${FIELD} mt-1`}
            type="number"
            min="1"
            value={rate}
            onChange={(event) => onRateChange(event.target.value)}
          />
        </label>
        <label className={NUMBER_LABEL}>
          Years
          <input
            className={`${FIELD} mt-1`}
            type="number"
            min="1"
            value={years}
            onChange={(event) => onYearsChange(event.target.value)}
          />
        </label>
      </div>
      {result && (
        <div className="mt-3 rounded-lg bg-[var(--eh-soft)] p-3">
          <strong className="block text-[18px] font-bold text-[var(--eh-ink)]">
            p ≈ {formatProbability(result.probability)}
          </strong>
          <small className="mt-1 block text-[12px] text-ink3">
            after {formatBigCount(result.total)} {plural(Math.round(result.total), 'identifier')}
          </small>
          <small className="mt-2 block text-[12px] text-ink3">
            1% odds at {formatBigCount(result.onePercent)} · 50% at{' '}
            {formatBigCount(result.fiftyPercent)}
          </small>
        </div>
      )}
      {bits < 128 && (
        <p className="mt-2 text-[12px] text-ink3">
          Time-ordered flavors (v7, ULID) only risk collision inside the same millisecond —
          real-world odds are far lower than this whole-space bound.
        </p>
      )}
    </PanelShell>
  );
}

export interface AltId {
  readonly id: 'ulid' | 'nano' | 'hex';
  readonly title: string;
  readonly meta: string;
  readonly value: string;
  readonly regenerate: () => void;
  /** A length slider: its value, bounds, name and change handler. */
  readonly length?: {
    readonly value: number;
    readonly min: number;
    readonly max: number;
    readonly label: string;
    readonly onChange: (length: number) => void;
  };
}

/** Sibling identifier formats (ULID, Nano ID, hex tokens), minted locally. */
export function AltIdsPanel({
  ids,
  copied,
  onCopy,
  onClose,
}: CopyProps & { readonly ids: readonly AltId[] }) {
  return (
    <PanelShell title="Beyond UUID" icon={DnaIcon} onClose={onClose}>
      <p className="text-[12px] text-ink3">
        Sibling identifier formats, minted locally like everything else.
      </p>
      {ids.map((entry) => (
        <div key={entry.id} className="mt-3 rounded-lg border border-edge bg-panel2 p-2.5">
          <div className="flex items-center justify-between gap-2">
            <strong className="text-[12px] font-bold">{entry.title}</strong>
            <div className="flex shrink-0 items-center gap-1">
              <button
                tabIndex={0}
                className={ICON_BUTTON}
                type="button"
                onClick={entry.regenerate}
                aria-label={`Regenerate ${entry.title}`}
              >
                <DicesIcon size={13} />
              </button>
              <button
                tabIndex={0}
                className={ICON_BUTTON}
                type="button"
                onClick={() => onCopy(entry.value, `alt-${entry.id}`)}
                aria-label={`Copy ${entry.title}`}
              >
                {copied === `alt-${entry.id}` ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
              </button>
            </div>
          </div>
          <code className="mt-1 block break-all font-mono text-[12px] text-[var(--eh-ink)]">
            {entry.value || '…'}
          </code>
          <small className="mt-1 block text-[12px] text-ink3">{entry.meta}</small>
          {entry.length && (
            <input
              className="mt-2 h-1 w-full cursor-pointer accent-[var(--eh)]"
              type="range"
              min={String(entry.length.min)}
              max={String(entry.length.max)}
              value={entry.length.value}
              onChange={(event) => entry.length?.onChange(Number(event.target.value))}
              aria-label={entry.length.label}
            />
          )}
        </div>
      ))}
    </PanelShell>
  );
}
