import { SparklesIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { ErpFormPreset } from '@erp/kit/entity';

/**
 * Starter preset selector rendered at the top of create forms so users can
 * pre-populate common record configurations in one click.
 */
export function EntityFormPresets({
  presets,
  activeId,
  onSelect,
}: {
  readonly presets: readonly ErpFormPreset[];
  readonly activeId: string | null;
  readonly onSelect: (preset: ErpFormPreset | null) => void;
}) {
  if (presets.length === 0) return null;
  const active = presets.find((p) => p.id === activeId);

  return (
    <div
      role="region"
      aria-label="Form templates"
      className="mb-3 rounded-[var(--radius)] border border-edge bg-panel2/60 p-2.5"
    >
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <span
          className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 font-medium text-ink2')}
        >
          <SparklesIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
          <span>Start from template</span>
        </span>
        {active && (
          <button
            tabIndex={0}
            type="button"
            onClick={() => onSelect(null)}
            className={cn(
              chromeText.xs,
              focusRing,
              'rounded px-1.5 py-0.5 text-ink3 hover:text-ink',
            )}
          >
            Reset defaults
          </button>
        )}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {presets.map((preset) => {
          const selected = preset.id === activeId;
          return (
            <button
              tabIndex={0}
              key={preset.id}
              type="button"
              aria-pressed={selected}
              title={preset.description}
              onClick={() => onSelect(selected ? null : preset)}
              className={cn(
                chromeText.xs,
                RADIUS_CTRL,
                focusRing,
                'border px-2.5 py-1 font-medium transition-colors',
                selected
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge bg-panel text-ink2 hover:border-edge2 hover:text-ink',
              )}
            >
              {preset.label}
            </button>
          );
        })}
      </div>
      {active?.description && (
        <p className={cn(chromeText.xs, 'mt-1.5 mb-0 text-ink3')}>{active.description}</p>
      )}
    </div>
  );
}
