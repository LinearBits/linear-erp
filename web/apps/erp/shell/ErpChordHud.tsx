import { chromeText, cn } from '@linearbits/sdk/ui';
import type { NavChord } from '@erp/kit/navChords';

/**
 * Brief floating indicator shown while a `g` navigation chord is awaiting its
 * second key (ported from archived linear-erp `ShortcutIndicator`).
 */
export function ErpChordHud({
  pending,
  chords,
}: {
  readonly pending: boolean;
  readonly chords: readonly NavChord[];
}) {
  if (!pending) return null;
  return (
    <div
      role="status"
      aria-live="polite"
      data-print="hide"
      className={cn(
        chromeText.xs,
        'erp-chord-hud fixed bottom-[max(1rem,env(safe-area-inset-bottom))] left-1/2 z-[var(--z-toast)] flex max-w-[calc(100vw-2rem)] -translate-x-1/2 flex-wrap items-center gap-x-2.5 gap-y-1 rounded-2xl border border-border-overlay bg-overlay px-3.5 py-1.5 text-ink shadow-theme-lg',
      )}
    >
      <span className="inline-flex items-center gap-1 font-semibold text-[var(--eh-ink)]">
        <kbd className="erp-kbd">g</kbd>
        <span>Go to…</span>
      </span>
      <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-ink2">
        {chords.map((chord) => (
          <span key={chord.key} className="inline-flex items-center gap-1">
            <kbd className="erp-kbd">{chord.key}</kbd>
            <span>{chord.label}</span>
          </span>
        ))}
      </span>
      <span className="text-ink3">Esc</span>
    </div>
  );
}
