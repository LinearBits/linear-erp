import { useId } from 'react';
import { SlidersHorizontalIcon } from 'lucide-react';

/** The dashboard blocks a viewer can show or hide. */
interface DashboardBlocks {
  checklist: boolean;
  suggestions: boolean;
  news: boolean;
}

const BLOCKS: ReadonlyArray<{ key: keyof DashboardBlocks; label: string; hint: string }> = [
  { key: 'checklist', label: 'Setup checklist', hint: 'The steps to a first printed tag' },
  {
    key: 'suggestions',
    label: 'Templates for you',
    hint: 'Favourite, recently used and featured designs',
  },
  { key: 'news', label: 'What’s new', hint: 'Recent studio updates' },
];

/**
 * A folded card at the foot of the rail that shows or hides the dashboard's
 * optional blocks — and brings back a dismissed setup checklist.
 */
export function CustomizeCard({
  shown,
  onChange,
}: {
  shown: DashboardBlocks;
  onChange(block: keyof DashboardBlocks, show: boolean): void;
}) {
  const baseId = useId();
  return (
    <details className="dash-card dash-customize dash-o-customize">
      <summary className="dash-customize__summary">
        <SlidersHorizontalIcon size={14} strokeWidth={2} aria-hidden="true" />
        Customize this dashboard
      </summary>
      <div className="dash-customize__rows" role="group" aria-label="Show on the dashboard">
        {BLOCKS.map(({ key, label, hint }) => (
          <label key={key} className="dash-switch">
            <span className="dash-switch__text">
              <span id={`${baseId}-${key}`} className="dash-switch__label">
                {label}
              </span>
              <span id={`${baseId}-${key}-hint`} className="dash-switch__hint">
                {hint}
              </span>
            </span>
            <input
              type="checkbox"
              role="switch"
              className="dash-switch__input"
              checked={shown[key]}
              onChange={(event) => onChange(key, event.target.checked)}
              aria-labelledby={`${baseId}-${key}`}
              aria-describedby={`${baseId}-${key}-hint`}
            />
            <span className="switch" aria-hidden="true" />
          </label>
        ))}
      </div>
    </details>
  );
}
