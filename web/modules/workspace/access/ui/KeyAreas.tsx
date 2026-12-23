import { useMemo, useRef } from 'react';
import { XIcon } from 'lucide-react';
import {
  announce,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  RADIUS_CTRL,
} from '@linearbits/sdk/ui';
import { useFocusRescue } from '@erp/components/focusRescue';
import { countOf } from '@erp/kit/format';
import {
  canWrite,
  offeredAreas,
  writeLabel,
  type KeyAccess,
  type KeyArea,
  type KeyAreaChoice,
} from '../lib/apiKeyAreas';
import { resourceLabel } from '../lib/permissionAreas';

/** Gives a key single kinds of record, each to read or to read and write. */
export function KeyAreas({
  areas,
  choice,
  onChange,
}: {
  readonly areas: readonly KeyArea[];
  readonly choice: KeyAreaChoice;
  readonly onChange: (next: KeyAreaChoice) => void;
}) {
  const pickRef = useRef<HTMLSelectElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { rows: 'li', fallback: pickRef });
  const groups = useMemo(() => offeredAreas(areas), [areas]);
  const withheld = areas.length - groups.reduce((n, g) => n + g.areas.length, 0);
  const chosen = Object.keys(choice);
  return (
    <div className="flex flex-col gap-2">
      <Field
        label="Add one kind of record"
        hint={
          withheld > 0
            ? `${countOf(withheld, 'kind')} not offered, because your role does not show you all of them.`
            : 'For access narrower than the choices above, or outside them.'
        }
      >
        <select
          ref={pickRef}
          className={cn(INPUT_CLS, 'erp-select')}
          value=""
          disabled={areas.length === 0}
          onChange={(e) => {
            const resource = e.target.value;
            if (!resource) return;
            onChange({ ...choice, [resource]: 'read' });
            announce(`Added ${resourceLabel(resource)}`);
          }}
        >
          <option value="">Choose a kind of record</option>
          {groups.map(({ group, areas: list }) => (
            <optgroup key={group} label={group}>
              {list.map((area) => (
                <option
                  key={area.resource}
                  value={area.resource}
                  disabled={area.resource in choice}
                >
                  {resourceLabel(area.resource)}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </Field>
      {chosen.length > 0 && (
        <ul
          ref={listRef}
          aria-label="Kinds of record this key is given"
          className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
        >
          {chosen.map((resource) => {
            const area = areas.find((a) => a.resource === resource);
            const label = resourceLabel(resource);
            return (
              <li
                key={resource}
                className="flex flex-wrap items-center justify-between gap-2 px-[var(--erp-cell-x,0.75rem)] py-1"
              >
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 text-ink')}>{label}</span>
                {canWrite(area) ? (
                  <select
                    aria-label={`What the key may do with ${label}`}
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    value={choice[resource]}
                    onChange={(e) =>
                      onChange({ ...choice, [resource]: e.target.value as KeyAccess })
                    }
                  >
                    <option value="read">Read</option>
                    <option value="write">{writeLabel(area)}</option>
                  </select>
                ) : (
                  <span className={cn(chromeText.xs, 'text-ink3')}>Read</span>
                )}
                <button
                  type="button"
                  tabIndex={0}
                  onClick={() => {
                    const next = { ...choice };
                    delete next[resource];
                    onChange(next);
                    announce(`Removed ${label}`);
                  }}
                  className={cn(
                    focusRing,
                    RADIUS_CTRL,
                    'grid size-11 shrink-0 place-items-center text-ink3 hover:bg-badbg hover:text-bad sm:size-8',
                  )}
                  aria-label={`Remove ${label}`}
                  title={`Remove ${label}`}
                >
                  <XIcon className="size-3.5" aria-hidden="true" />
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
