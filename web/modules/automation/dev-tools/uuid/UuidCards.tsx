import { useMemo } from 'react';
import {
  BracesIcon,
  Code2Icon,
  FingerprintIcon,
  ShieldCheckIcon,
  SparklesIcon,
} from 'lucide-react';
import { CopyAction, PANEL } from '../shared/board';
import { CardHeading } from '../shared/CardHeading';
import { CODE_LANGUAGES } from '../shared/code-languages';
import { VERSION_SUMMARY, variantLabel, type UuidVersion } from './uuid-core';
import { codeFor, formatTimestamp } from './uuid-snippets';
import {
  collisionProbability,
  countForProbability,
  formatBigCount,
  formatProbability,
} from './sidebar-tools';
import type { UuidWorkspaceState } from './useUuidWorkspace';

// v4 has 122 random bits; ~2.71 quintillion ids for 50% collision odds.
const V4_RANDOM_BITS = 122;

const TONE_COLORS: Record<string, string> = {
  time: '#10b981',
  version: 'var(--accent)',
  variant: '#f43f5e',
  random: '#f59e0b',
  clock: '#0ea5e9',
  node: '#64748b',
  hash: 'var(--accent-hover, var(--accent))',
  fixed: '#94a3b8',
};

export interface UuidCardProps {
  readonly uuid: UuidWorkspaceState;
  readonly onFocus: () => void;
}

/** Card 02: the identifier's bit layout and every field it encodes. */
export function InspectCard({ uuid, onFocus }: UuidCardProps) {
  const { info } = uuid;
  const legendTones = useMemo(() => {
    const seen = new Map<string, string>();
    for (const segment of info.segments) {
      if (!seen.has(segment.tone)) seen.set(segment.tone, segment.label);
    }
    return Array.from(seen.entries());
  }, [info.segments]);
  const rows = [
    {
      label: 'Version',
      value: `${info.versionLabel}${info.version ? ` — ${VERSION_SUMMARY[`v${info.version}` as UuidVersion] ?? 'vendor-defined'}` : ''}`,
    },
    { label: 'Variant', value: variantLabel(info.variant) },
    {
      label: 'Encoded time',
      value:
        info.timestampMs !== null ? formatTimestamp(info.timestampMs) : 'none — no timestamp bits',
    },
    ...(info.clockSeq !== null ? [{ label: 'Clock sequence', value: String(info.clockSeq) }] : []),
    ...(info.node !== null ? [{ label: 'Node', value: info.node }] : []),
    {
      label: 'Randomness',
      value:
        info.randomBits > 0
          ? `${info.randomBits} bits`
          : info.version === 3 || info.version === 5
            ? 'none — fully deterministic'
            : 'none',
    },
  ];
  return (
    <section
      className={`card inspect-card w-full p-4 before:from-emerald-500 min-[621px]:ps-8 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-emerald-600 dark:text-emerald-400"
        step="02"
        icon={<FingerprintIcon size={12} />}
        lead="Next"
        action="Decode"
        title="Read its anatomy"
        onFocus={onFocus}
      >
        <span className="selection-badge inline-flex items-center rounded-full border border-edge bg-panel2 px-2.5 py-1.5 font-mono text-[9px] font-bold text-emerald-600 dark:text-emerald-400">
          {info.isNil ? 'nil' : info.isMax ? 'max' : info.version ? `v${info.version}` : '?'}
        </span>
      </CardHeading>

      <div className="anatomy-strip mt-3" role="group" aria-label="Bit layout of this identifier">
        <div className="flex h-6 w-full overflow-hidden rounded-lg">
          {info.segments.map((segment, index) => (
            <span
              key={index}
              className="anatomy-segment h-full"
              style={{
                width: `${(segment.bits / 128) * 100}%`,
                background: TONE_COLORS[segment.tone],
                opacity: segment.tone === 'version' || segment.tone === 'variant' ? 1 : 0.75,
              }}
              title={`${segment.label} — ${segment.bits} bits`}
            />
          ))}
        </div>
        <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1">
          {legendTones.map(([tone, label]) => (
            <span
              key={tone}
              className="inline-flex items-center gap-1 text-[8px] font-semibold text-ink3"
            >
              <i className="size-2 rounded-full" style={{ background: TONE_COLORS[tone] }} />{' '}
              {label}
            </span>
          ))}
        </div>
      </div>

      <div className="anatomy-list mt-3 grid gap-1.5">
        {rows.map((entry) => (
          <div
            className="grid min-h-9 grid-cols-[92px_minmax(0,1fr)] items-center gap-2 rounded-xl border border-edge bg-panel2 px-2.5 py-1.5"
            key={entry.label}
          >
            <span className="text-[8px] font-bold uppercase tracking-[.06em] text-ink3">
              {entry.label}
            </span>
            <span
              className="truncate font-mono text-[10px] font-semibold tabular-nums text-emerald-700 dark:text-emerald-300"
              title={entry.value}
            >
              {entry.value}
            </span>
          </div>
        ))}
      </div>
    </section>
  );
}

/** Card 03: the identifier in every spelling, each one copyable. */
export function FormatsCard({ uuid, onFocus }: UuidCardProps) {
  const { formats } = uuid;
  return (
    <section
      className={`card formats-card w-full p-[15px] before:from-accent min-[621px]:pt-7 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-accent-text"
        step="03"
        icon={<BracesIcon size={12} />}
        lead="Take it"
        action="Copy"
        title="Copy any shape"
        onFocus={onFocus}
      >
        <span className="count-badge grid size-7 place-items-center rounded-full border border-edge bg-panel2 font-mono text-[10px] font-bold text-accent-text">
          {formats.length}
        </span>
      </CardHeading>
      <div className="format-list code-scroll nowheel mt-2.5 grid max-h-[228px] overflow-y-auto pe-1 max-[620px]:max-h-[300px]">
        {formats.map((entry, index) => (
          <div
            className="format-row grid min-h-8 grid-cols-[72px_minmax(0,1fr)_28px] items-center gap-2 border-b border-edge last:border-0 max-[620px]:min-h-10 max-[620px]:grid-cols-[76px_minmax(0,1fr)_32px]"
            key={entry.label}
          >
            <span className="text-[8px] font-bold text-ink3">{entry.label}</span>
            <code className="truncate font-mono text-[9px] tabular-nums" title={entry.value}>
              {entry.value}
            </code>
            <CopyAction
              value={entry.value}
              id={`format-${index}`}
              label={entry.label}
              copied={uuid.copied}
              onCopy={uuid.copy}
            />
          </div>
        ))}
      </div>
    </section>
  );
}

/** Card 05: the identifier as code in each language, and the collision horizon. */
export function CodeCard({ uuid, onFocus }: UuidCardProps) {
  const { language, version, current } = uuid;
  const code = useMemo(() => codeFor(language, version, current), [language, version, current]);
  const fiftyPercentCount = useMemo(() => countForProbability(0.5, V4_RANDOM_BITS), []);
  const sessionMinted = uuid.history.length + uuid.bulk.bulkList.length;
  const sessionOdds = collisionProbability(Math.max(sessionMinted, 2), V4_RANDOM_BITS);
  return (
    <section
      className={`card code-card w-full p-[15px] before:from-rose-500 min-[621px]:ps-8 max-[620px]:pt-8 ${PANEL}`}
    >
      <CardHeading
        kind="compact"
        eyebrow="text-rose-600 dark:text-rose-400"
        step="05"
        icon={<Code2Icon size={12} />}
        lead="Finish"
        action="Ship"
        title="Drop it into code"
        onFocus={onFocus}
      >
        <CopyAction
          value={code}
          id="code"
          label="code snippet"
          copied={uuid.copied}
          onCopy={uuid.copy}
        />
      </CardHeading>
      <div
        className="language-tabs nowheel mt-3 flex gap-1.5 overflow-x-auto"
        role="tablist"
        aria-label="Programming languages"
      >
        {CODE_LANGUAGES.map((entry) => (
          <button
            tabIndex={0}
            className={`min-h-7 shrink-0 rounded-lg px-2.5 text-[8px] font-bold transition max-[620px]:min-h-8 max-[620px]:flex-1 ${language === entry ? 'is-active bg-rose-500 text-white' : 'bg-panel2 text-ink3 hover:bg-rose-500 hover:text-white'}`}
            key={entry}
            onClick={() => {
              uuid.setLanguage(entry);
            }}
            role="tab"
            aria-selected={language === entry}
            type="button"
          >
            {entry === 'JavaScript' ? 'JS' : entry}
          </button>
        ))}
      </div>
      <pre className="code-scroll nowheel mt-2 max-h-[108px] min-h-[108px] overflow-auto rounded-[14px] border border-white/10 bg-[#151720] p-3 text-[#c9ffd5] max-[820px]:max-h-[118px] max-[820px]:min-h-[118px]">
        <code className="whitespace-pre-wrap font-mono text-[8.5px] leading-relaxed">{code}</code>
      </pre>
      <div className="horizon-card mt-2 grid grid-cols-[auto_minmax(0,1fr)_minmax(55px,.75fr)_auto] items-center gap-2 rounded-xl bg-rose-50 p-2 text-rose-500 dark:bg-rose-500/10 dark:text-rose-400">
        <span className="horizon-icon grid size-7 place-items-center rounded-lg bg-rose-500/10">
          <ShieldCheckIcon size={15} />
        </span>
        <div>
          <strong className="block text-[9px] text-ink">Collision horizon</strong>
          <small className="mt-0.5 block text-[7px]">
            {formatBigCount(fiftyPercentCount)} v4 IDs for 50% odds · session ≈{' '}
            {formatProbability(sessionOdds)}
          </small>
        </div>
        <div className="horizon-meter h-1.5 overflow-hidden rounded-full bg-rose-500/15">
          <i
            className="block h-full rounded-full bg-rose-500"
            style={{
              width: `${Math.min(100, Math.max(0.6, (Math.log10(Math.max(sessionMinted, 1) + 1) / Math.log10(fiftyPercentCount)) * 100))}%`,
            }}
          />
        </div>
        <SparklesIcon size={14} />
      </div>
    </section>
  );
}
