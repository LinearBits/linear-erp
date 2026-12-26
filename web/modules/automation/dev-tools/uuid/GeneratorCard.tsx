import {
  CheckIcon,
  CopyIcon,
  DicesIcon,
  HistoryIcon,
  Link2Icon,
  Wand2Icon,
  ZapIcon,
} from 'lucide-react';
import { Tabs } from '@linearbits/sdk/ui';
import { PANEL, QUICK_BUTTON, SMALL_BUTTON } from '../shared/board';
import { CardHeading } from '../shared/CardHeading';
import { bytesToBase64, NAMESPACES, VERSION_SUMMARY, VERSIONS, variantLabel } from './uuid-core';
import type { NamespaceChoice, UuidWorkspaceState } from './useUuidWorkspace';

const FIELD_SHELL =
  'field-shell min-w-0 rounded-[14px] border bg-panel2 px-2.5 pb-2 pt-2 transition focus-within:border-[var(--eh)] focus-within:ring-4 focus-within:ring-[var(--eh-soft-2)]';
const NAME_INPUT =
  'mt-1.5 h-7 w-full min-w-0 border-0 bg-transparent font-mono text-[12px] font-bold outline-none';

/** Card 01: pick a version, mint, copy any variant, or paste an identifier to inspect. */
export function GeneratorCard({
  uuid,
  onFocus,
}: {
  readonly uuid: UuidWorkspaceState;
  readonly onFocus: () => void;
}) {
  const { current, version, nsChoice, info, copied, copy } = uuid;
  const hashed = version === 'v3' || version === 'v5';
  const hashName = `Name to hash (${version === 'v3' ? 'MD5' : 'SHA-1'} · deterministic)`;
  const quickCopies = [
    ['q-upper', 'UPPER', current.toUpperCase()],
    ['q-compact', 'no-dash', current.replace(/-/g, '')],
    ['q-braces', '{braces}', `{${current}}`],
    ['q-urn', 'URN', `urn:uuid:${current}`],
    ['q-b64', 'Base64', bytesToBase64(uuid.currentBytes)],
  ] as const;
  return (
    <section
      className={`card generator-card w-full p-[clamp(16px,1.6vw,21px)] before:from-accent ${PANEL}`}
    >
      <CardHeading
        kind="hero"
        eyebrow="text-accent-text"
        step="01"
        icon={<ZapIcon size={12} fill="currentColor" />}
        lead="Start here"
        action="Mint"
        title="Mint an identifier."
        onFocus={onFocus}
      >
        <div className="flex shrink-0 items-center gap-1.5">
          <button
            tabIndex={0}
            className="share-button nodrag grid size-9 place-items-center rounded-xl border border-edge bg-panel text-ink3 transition hover:-translate-y-px hover:border-[var(--eh)] hover:text-[var(--eh-ink)]"
            type="button"
            onClick={uuid.shareUuid}
            aria-label="Copy shareable link to this identifier"
            title="Copy shareable link"
          >
            {copied === 'share' ? <CheckIcon size={15} /> : <Link2Icon size={15} />}
          </button>
          <button
            tabIndex={0}
            className="now-button nodrag inline-flex min-h-9 shrink-0 items-center justify-center gap-2 rounded-xl bg-ink px-3.5 text-[11px] font-bold text-bg shadow-lg shadow-ink/15 transition hover:-translate-y-px dark:bg-[var(--eh)]"
            type="button"
            onClick={() => uuid.mint()}
            aria-keyshortcuts="N"
          >
            <DicesIcon size={14} /> Mint new
          </button>
        </div>
      </CardHeading>

      <div className="version-row nodrag mt-3 flex items-center gap-1 overflow-x-auto quick-scroll nowheel">
        <span className="me-1 shrink-0 font-sans text-[12px] font-normal uppercase tracking-[.04em] text-ink3">
          Version
        </span>
        <Tabs
          unstyled
          aria-label="UUID version"
          className="flex items-center gap-1"
          value={version}
          onChange={uuid.chooseVersion}
          items={VERSIONS.map((entry) => ({
            id: entry,
            label: entry === 'nil' ? 'Nil' : entry === 'max' ? 'Max' : entry,
            buttonProps: {
              title: VERSION_SUMMARY[entry],
              className: `min-h-8 shrink-0 rounded-lg border px-2.5 text-[10px] font-semibold transition ${version === entry ? 'border-border-brand bg-primary-solid text-primary-solid-foreground' : 'border-border-default bg-surface-100 text-foreground-light hover:border-border-control-hover hover:bg-surface-200 hover:text-foreground'}`,
            },
          }))}
        />
      </div>

      {hashed && (
        <div className="namespace-grid nodrag mt-2 grid grid-cols-[130px_minmax(0,1fr)] items-end gap-2 max-[620px]:grid-cols-1">
          <div className={`${FIELD_SHELL} border-edge`}>
            <label htmlFor="ns-select">Namespace</label>
            <select
              className="mt-1.5 h-7 w-full cursor-pointer border-0 bg-transparent font-mono text-[12px] font-bold outline-none"
              id="ns-select"
              value={nsChoice}
              onChange={(event) => uuid.changeNsChoice(event.target.value as NamespaceChoice)}
            >
              {NAMESPACES.map((entry) => (
                <option key={entry.id} value={entry.id}>
                  {entry.label}
                </option>
              ))}
              <option value="custom">Custom…</option>
            </select>
          </div>
          {nsChoice === 'custom' ? (
            <div
              className={`${FIELD_SHELL} ${uuid.namespaceValid ? 'border-edge' : 'has-error border-bad'}`}
            >
              <label htmlFor="ns-custom">Custom namespace UUID</label>
              <input
                className="mt-1.5 h-7 w-full min-w-0 border-0 bg-transparent font-mono text-[12px] font-bold tabular-nums outline-none"
                id="ns-custom"
                value={uuid.customNs}
                onChange={(event) => uuid.changeCustomNs(event.target.value)}
                placeholder="00000000-0000-0000-0000-000000000000"
                aria-invalid={!uuid.namespaceValid}
                aria-describedby={uuid.namespaceValid ? undefined : 'ns-custom-error'}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
              />
              {!uuid.namespaceValid && (
                <small id="ns-custom-error">Enter a valid UUID to use as the namespace</small>
              )}
            </div>
          ) : (
            <div className={`${FIELD_SHELL} border-edge`}>
              <label htmlFor="ns-name">{hashName}</label>
              <input
                className={NAME_INPUT}
                id="ns-name"
                value={uuid.nsName}
                onChange={(event) => uuid.changeNsName(event.target.value)}
                placeholder="example.com"
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
              />
            </div>
          )}
        </div>
      )}
      {hashed && nsChoice === 'custom' && (
        <div className={`${FIELD_SHELL} nodrag mt-2 border-edge`}>
          <label htmlFor="ns-name-custom">{hashName}</label>
          <input
            className={NAME_INPUT}
            id="ns-name-custom"
            value={uuid.nsName}
            onChange={(event) => uuid.changeNsName(event.target.value)}
            placeholder="example.com"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
          />
        </div>
      )}

      <div className="hero-result mt-2 grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 rounded-[var(--radius)] border border-border-default bg-surface-75 px-3 py-2.5">
        <div className="min-w-0">
          <span className="heading-meta block text-foreground-lighter">
            {info.versionLabel} · {variantLabel(info.variant)}
            {info.randomBits > 0 ? ` · ${info.randomBits} random bits` : ''}
          </span>
          <strong className="mt-1 block break-all font-mono text-[clamp(15px,1.9vw,23px)] font-medium tracking-[-.025em] tabular-nums text-foreground">
            {current}
          </strong>
        </div>
        <button
          tabIndex={0}
          className="copy-primary inline-flex min-h-9 items-center justify-center gap-2 rounded-[var(--radius)] border border-border-brand bg-primary-solid px-3 text-xs font-medium text-primary-solid-foreground transition-colors hover:bg-primary-solid-hover active:scale-[0.98]"
          type="button"
          onClick={() => copy(current, 'hero')}
          aria-keyshortcuts="C"
        >
          {copied === 'hero' ? <CheckIcon size={15} /> : <CopyIcon size={15} />}
          {copied === 'hero' ? 'Copied' : 'Copy'}
        </button>
      </div>

      <div
        className="quick-actions quick-scroll nowheel mt-2 flex items-center gap-1 overflow-x-auto max-[620px]:-me-4 max-[620px]:pe-4"
        role="group"
        aria-label="Quick copy variants"
      >
        <span className="me-1 shrink-0 font-sans text-[12px] font-normal uppercase tracking-[.04em] text-ink3">
          Quick copy
        </span>
        {quickCopies.map(([id, label, value]) => (
          <button
            tabIndex={0}
            key={id}
            className={QUICK_BUTTON}
            type="button"
            onClick={() => copy(value, id)}
          >
            {copied === id ? <CheckIcon size={13} /> : null} {label}
          </button>
        ))}
      </div>

      <form
        className="paste-row mt-2 flex items-center gap-1.5"
        onSubmit={(event) => {
          event.preventDefault();
          uuid.applyPaste();
        }}
      >
        <span
          className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent/10 text-accent-text"
          aria-hidden="true"
        >
          <Wand2Icon size={13} />
        </span>
        <input
          className={`h-8 w-full min-w-0 rounded-lg border bg-panel px-2.5 font-mono text-[11px] tabular-nums outline-none transition placeholder:font-sans placeholder:text-ink3 focus:border-[var(--eh)] ${uuid.pasteError ? 'border-bad' : 'border-edge'}`}
          value={uuid.pasteText}
          onChange={(event) => uuid.changePasteText(event.target.value)}
          placeholder='Inspect any UUID — paste "{…}", "urn:uuid:…", or bare hex, then Enter'
          aria-label="Paste a UUID to inspect"
          aria-invalid={uuid.pasteError}
          enterKeyHint="go"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
        />
        <button type="submit" className="sr-only" tabIndex={-1}>
          Inspect pasted UUID
        </button>
      </form>

      {uuid.mounted && uuid.recents.length > 0 && (
        <div
          className="recents-row quick-scroll nowheel mt-2 flex items-center gap-1 overflow-x-auto"
          role="group"
          aria-label="Recently minted identifiers"
        >
          <span className="me-1 inline-flex shrink-0 items-center gap-1 font-sans text-[11px] uppercase tracking-[.04em] text-ink3">
            <HistoryIcon size={11} /> Recent
          </span>
          {uuid.recents.map((entry) => (
            <button
              tabIndex={0}
              className={`${SMALL_BUTTON} nodrag shrink-0 font-mono tabular-nums`}
              type="button"
              key={entry}
              onClick={() => uuid.adoptUuid(entry)}
              title={entry}
            >
              {entry.slice(0, 8)}…
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
