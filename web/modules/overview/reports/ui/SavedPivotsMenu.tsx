import { useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { BookmarkIcon, BookmarkPlusIcon, CheckIcon, Trash2Icon } from 'lucide-react';
import {
  announce,
  Btn,
  chromeText,
  cn,
  ConfirmDialog,
  focusRing,
  RADIUS_CTRL,
  TextInput,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { ErpMenu } from '@erp/components/ErpMenu';
import {
  MAX_PIVOT_NAME,
  pivotSearch,
  removePivot,
  sameSetup,
  savePivot,
  type PivotSetup,
  type SavedPivot,
} from '../lib/savedPivots';

const newId = () =>
  typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `p-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;

/**
 * Save the pivot on screen under a name, and reopen or forget saved ones
 * (after a confirmation). A saved pivot is a link, so it also opens in a new tab.
 */
export function SavedPivotsMenu({
  saved,
  onChange,
  current,
  suggestedName,
  entityLabel,
}: {
  readonly saved: readonly SavedPivot[];
  readonly onChange: (change: (list: readonly SavedPivot[]) => readonly SavedPivot[]) => void;
  readonly current: PivotSetup;
  readonly suggestedName: string;
  readonly entityLabel: (entityId: string) => string;
}) {
  const match = saved.find((p) => sameSetup(p, current));
  const [name, setName] = useState('');
  const [forgetting, setForgetting] = useState<SavedPivot | null>(null);
  const nameId = useId();
  const base = erpModulePath('reports', 'pivot');
  return (
    <>
      <ErpMenu
        label={match ? `Saved pivot: ${match.name}` : 'Saved pivots'}
        icon={
          match ? (
            <BookmarkIcon
              aria-hidden="true"
              className="size-3.5 fill-current text-[var(--eh-ink)]"
            />
          ) : (
            <BookmarkPlusIcon aria-hidden="true" className="size-3.5" />
          )
        }
        text={saved.length > 0 ? `Saved (${formatCount(saved.length)})` : 'Save'}
      >
        {(close) => (
          <div className="flex w-[min(20rem,80vw)] flex-col gap-2">
            <form
              className="flex flex-col gap-1.5 border-b border-edge pb-2"
              onSubmit={(event) => {
                event.preventDefault();
                const chosen = (name.trim() || suggestedName).slice(0, MAX_PIVOT_NAME);
                onChange((list) => savePivot(list, chosen, current, new Date(), newId));
                setName('');
                close();
                announce(`Saved “${chosen}”.`);
              }}
            >
              <label className={cn(chromeText.xs, 'font-medium text-ink3')} htmlFor={nameId}>
                {match ? `Saved as “${match.name}”. Save a copy as` : 'Save this pivot as'}
              </label>
              <span className="flex gap-1.5">
                <TextInput
                  id={nameId}
                  value={name}
                  maxLength={MAX_PIVOT_NAME}
                  autoComplete="off"
                  placeholder={suggestedName}
                  onChange={(e) => setName(e.target.value)}
                />
                <Btn type="submit" variant="primary" size="xs">
                  Save
                </Btn>
              </span>
              <span className={cn(chromeText.xs, 'text-ink3')}>
                Kept in this browser for this company. The same name replaces the older one.
              </span>
            </form>
            {saved.length === 0 ? (
              <p className={cn(chromeText.xs, 'px-1 pb-1 text-ink3')}>
                No saved pivots yet. Saved ones open with one click from here.
              </p>
            ) : (
              <ul
                aria-label="Saved pivots"
                className="flex max-h-72 flex-col gap-0.5 overflow-y-auto"
              >
                {saved.map((pivot) => {
                  const active = pivot.id === match?.id;
                  return (
                    <li key={pivot.id} className="flex items-center gap-1">
                      <Link
                        to={`${base}?${pivotSearch(pivot)}`}
                        onClick={close}
                        aria-current={active ? 'true' : undefined}
                        className={cn(
                          focusRing,
                          RADIUS_CTRL,
                          'flex min-w-0 flex-1 flex-col px-2 py-1 hover:bg-[var(--eh-soft)]',
                          active && 'bg-[var(--eh-soft)]',
                        )}
                      >
                        <span
                          className={cn(chromeText.sm, 'flex items-center gap-1 truncate text-ink')}
                        >
                          {active && <CheckIcon aria-hidden="true" className="size-3 shrink-0" />}
                          <span className="truncate">{pivot.name}</span>
                        </span>
                        <span className={cn(chromeText.xs, 'truncate text-ink3')}>
                          {`${entityLabel(pivot.entity)}${pivot.view === 'chart' ? ' · chart' : ''}`}
                        </span>
                      </Link>
                      <button
                        tabIndex={0}
                        type="button"
                        aria-label={`Forget ${pivot.name}`}
                        title="Forget"
                        onClick={() => {
                          close();
                          setForgetting(pivot);
                        }}
                        className={cn(
                          focusRing,
                          RADIUS_CTRL,
                          'grid size-8 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-bad',
                        )}
                      >
                        <Trash2Icon aria-hidden="true" className="size-3.5" />
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>
        )}
      </ErpMenu>
      <ConfirmDialog
        open={forgetting !== null}
        title={`Forget “${forgetting?.name ?? ''}”?`}
        body="The saved pivot is removed from this browser. The records it groups stay as they are."
        confirmLabel="Forget"
        onConfirm={() => {
          if (forgetting) {
            onChange((list) => removePivot(list, forgetting.id));
            announce(`Forgot “${forgetting.name}”.`);
          }
          setForgetting(null);
        }}
        onClose={() => setForgetting(null)}
      />
    </>
  );
}
