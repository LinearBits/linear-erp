import { CheckIcon, CopyIcon, DicesIcon, LayersIcon } from 'lucide-react';
import { useState } from 'react';
import { SearchField } from '@erp/components/HubParts';
import { CopyButton } from '@erp/components/CopyButton';
import { countOf, formatCount } from '@erp/kit/format';
import { COPY_BUTTON, PANEL, SMALL_BUTTON, smallButton } from '../shared/board';
import { CardHeading } from '../shared/CardHeading';
import { BULK_VERSIONS } from './useBulkMint';
import type { BulkOptions } from './uuid-snippets';
import type { UuidCardProps } from './UuidCards';

const BULK_PRESETS = [10, 50, 100, 500, 1000];
const BULK_ON = 'border-warn text-warn';
const SHAPES: readonly (readonly [keyof BulkOptions, string])[] = [
  ['upper', 'ABC'],
  ['hyphens', 'a-b'],
  ['braces', '{x}'],
  ['quotes', '"x"'],
];
const DOWNLOADS = ['txt', 'csv', 'json'] as const;

/** Card 04: a batch of up to a thousand identifiers, shaped, copied or downloaded at once. */
export function BulkCard({ uuid, onFocus }: UuidCardProps) {
  const { version, copied, copy, bulk } = uuid;
  const { bulkCount, bulkLines, bulkOptions } = bulk;
  const [draft, setDraft] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const needle = search.trim().toLowerCase();
  const matches = needle
    ? bulkLines.filter((line) => line.toLowerCase().includes(needle))
    : bulkLines;
  const count = Number(draft);
  const canApply = Number.isInteger(count) && count >= 1 && count <= 1000;

  function changeCount(value: number) {
    setDraft(null);
    bulk.setBulkCount(value);
  }

  return (
    <section
      className={`card bulk-card w-full p-[15px] before:from-warn min-[621px]:ps-8 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-warn"
        step="04"
        icon={<LayersIcon size={12} />}
        lead="Scale"
        action="Multiply"
        title="Mint them in bulk"
        onFocus={onFocus}
      >
        <button
          tabIndex={0}
          className={`nodrag ${COPY_BUTTON}`}
          type="button"
          onClick={bulk.regenerate}
          aria-label="Regenerate the batch"
          title="Regenerate the batch"
        >
          <DicesIcon size={14} />
        </button>
      </CardHeading>
      <div className="bulk-hero mt-3 rounded-[14px] bg-warnbg p-3">
        <strong className="block font-[family-name:var(--font-playful)] text-2xl font-semibold leading-none tracking-[-.025em]">
          {formatCount(bulkCount)} × {bulk.bulkVersion}
        </strong>
        <span className="mt-1.5 block font-mono text-[12px] font-semibold tabular-nums text-warn">
          {countOf(bulkCount * 16, 'byte')} of identifier ·{' '}
          {!BULK_VERSIONS.includes(version)
            ? `${version} is deterministic — bulk mints v4`
            : 'fresh every regenerate'}
        </span>
      </div>
      <form
        className="nodrag mt-2.5 flex items-center gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          if (canApply) changeCount(count);
        }}
      >
        <input
          className="min-w-0 flex-1 rounded-lg border border-edge bg-panel2 px-2 py-1 text-sm text-ink"
          type="number"
          min="1"
          max="1000"
          step="1"
          required
          aria-label="Exact batch size"
          value={draft ?? bulkCount}
          onChange={(event) => setDraft(event.target.value)}
        />
        <button
          type="submit"
          tabIndex={canApply ? 0 : -1}
          className={SMALL_BUTTON}
          disabled={!canApply}
        >
          Set size
        </button>
      </form>
      <input
        className="bulk-range mt-4 h-1 w-full cursor-pointer accent-warn"
        type="range"
        min="1"
        max="1000"
        value={bulkCount}
        onChange={(event) => changeCount(Number(event.target.value))}
        aria-label="How many identifiers to mint"
      />
      <div className="range-labels mt-1.5 flex justify-between text-[12px] font-semibold text-ink3">
        <span>1</span>
        <span>{formatCount(500)}</span>
        <span>{formatCount(1000)}</span>
      </div>
      <div className="bulk-presets mt-2.5 grid grid-cols-5 gap-1.5">
        {BULK_PRESETS.map((preset) => (
          <button
            tabIndex={0}
            className={smallButton(bulkCount === preset, BULK_ON)}
            type="button"
            aria-pressed={bulkCount === preset}
            key={preset}
            onClick={() => changeCount(preset)}
          >
            {formatCount(preset)}
          </button>
        ))}
      </div>
      <div
        className="bulk-toggles mt-2.5 grid grid-cols-4 gap-1.5"
        role="group"
        aria-label="Batch formatting"
      >
        {SHAPES.map(([key, label]) => (
          <button
            tabIndex={0}
            key={key}
            className={`${smallButton(bulkOptions[key], BULK_ON)} font-mono`}
            type="button"
            aria-pressed={bulkOptions[key]}
            onClick={() => bulk.toggleOption(key)}
          >
            {label}
          </button>
        ))}
      </div>
      <div className="nodrag mt-2 flex items-center gap-2">
        <SearchField
          label="Find identifiers in batch"
          value={search}
          onChange={setSearch}
          placeholder="UUID or fragment"
        />
        {needle && matches.length > 0 && (
          <CopyButton label="Copy matching identifiers" value={matches.join('\n')} />
        )}
      </div>
      <div className="bulk-preview code-scroll nowheel mt-2.5 max-h-[92px] overflow-y-auto rounded-[10px] border border-edge bg-panel2 p-2 font-mono text-[12px] leading-relaxed tabular-nums text-ink2">
        {matches.slice(0, 6).map((line, index) => (
          <div className="truncate" key={index}>
            {line}
          </div>
        ))}
        {matches.length > 6 && (
          <div className="text-ink3">… {formatCount(matches.length - 6)} more</div>
        )}
        {needle && !matches.length && bulkLines.length > 0 && (
          <div role="status">No matching identifiers</div>
        )}
        {bulkLines.length === 0 && <div className="text-ink3">Minting…</div>}
      </div>
      <div className="bulk-actions mt-2.5 grid grid-cols-4 gap-1.5">
        <button
          tabIndex={0}
          className={SMALL_BUTTON}
          type="button"
          onClick={() => copy(bulkLines.join('\n'), 'bulk-copy')}
        >
          {copied === 'bulk-copy' ? <CheckIcon size={13} /> : <CopyIcon size={13} />} All
        </button>
        {DOWNLOADS.map((kind) => (
          <button
            tabIndex={0}
            key={kind}
            className={SMALL_BUTTON}
            type="button"
            onClick={() => bulk.downloadBulk(kind)}
          >
            .{kind}
          </button>
        ))}
      </div>
    </section>
  );
}
