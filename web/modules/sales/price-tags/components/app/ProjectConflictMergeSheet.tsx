import { useEffect, useMemo, useState, type JSX } from 'react';
import { CheckIcon, CopyPlusIcon, GitMergeIcon, XIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { matchTerms } from '@erp/kit/termSearch';
import { ErpSwitch } from '@erp/components/PageKit';
import type { ProjectDoc } from '../../lib/types';
import {
  applyMergeChoices,
  defaultMergeChoices,
  diffProjectDocs,
  type MergeChoice,
  type MergeDiffItem,
} from '../../store/mergeDocs';

const STATUS_LABEL: Record<MergeDiffItem['status'], string> = {
  modified: 'Changed in both',
  'local-only': 'Only yours',
  'remote-only': 'Only server',
};

export function ProjectConflictMergeSheet({
  local,
  remote,
  onApply,
  onKeepCopy,
  onClose,
}: {
  readonly local: ProjectDoc;
  readonly remote: ProjectDoc;
  onApply(merged: ProjectDoc): void;
  onKeepCopy(): void;
  onClose(): void;
}): JSX.Element {
  const diff = useMemo(() => diffProjectDocs(local, remote), [local, remote]);
  const [query, setQuery] = useState('');
  const [changedOnly, setChangedOnly] = useState(false);
  const matches = matchTerms(query);
  const visible = diff.items.filter(
    (item) =>
      (!changedOnly || item.status === 'modified') && matches(item.title, item.summary, item.kind),
  );
  const [choices, setChoices] = useState<Record<string, MergeChoice>>(() =>
    defaultMergeChoices(diff),
  );

  useEffect(() => {
    setChoices(defaultMergeChoices(diff));
  }, [diff]);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const setChoice = (key: string, choice: MergeChoice) => {
    setChoices((prev) => ({ ...prev, [key]: choice }));
  };

  const setAll = (choice: 'local' | 'remote') => {
    const next: Record<string, MergeChoice> = {};
    for (const item of diff.items) next[item.key] = choice;
    setChoices(next);
  };

  const optionsFor = (item: MergeDiffItem): Array<{ id: MergeChoice; label: string }> => {
    const opts: Array<{ id: MergeChoice; label: string }> = [
      { id: 'local', label: 'Keep mine' },
      { id: 'remote', label: 'Take server' },
    ];
    if (item.allowBoth) opts.push({ id: 'both', label: 'Keep both' });
    return opts;
  };

  return (
    <div
      className="erp-backdrop fixed inset-0 z-[var(--z-modal,100)] flex items-center justify-center p-4"
      role="dialog"
      aria-modal="true"
      aria-labelledby="pt-merge-title"
    >
      <div className="flex max-h-[85vh] w-full max-w-2xl flex-col overflow-hidden rounded-[var(--radius-lg)] border border-edge bg-panel shadow-xl">
        <div className="flex items-start justify-between gap-3 border-b border-edge px-4 py-3">
          <div className="flex items-start gap-2.5">
            <GitMergeIcon
              aria-hidden="true"
              className="mt-0.5 size-4 shrink-0 text-[var(--eh-ink)]"
            />
            <div>
              <h2 id="pt-merge-title" className="m-0 text-sm font-semibold text-ink">
                Compare &amp; merge project changes
              </h2>
              <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
                {diff.hasChanges
                  ? `${diff.items.length} item${diff.items.length === 1 ? '' : 's'} differ between this tab and the newer copy.`
                  : 'No item-level differences were found. Taking either copy keeps everything.'}
              </p>
            </div>
          </div>
          <Btn
            type="button"
            variant="ghost"
            size="sm"
            onClick={onClose}
            aria-label="Close merge dialog"
          >
            <XIcon aria-hidden="true" className="size-4" />
          </Btn>
        </div>

        {diff.hasChanges && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-panel2/50 px-4 py-2">
            <SearchField
              label="Find changes"
              placeholder="Label or product"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              className="max-w-56"
            />
            <ErpSwitch label="Changed in both" checked={changedOnly} onChange={setChangedOnly} />
            <span role="status" className={cn(chromeText.xs, 'text-ink3')}>
              {visible.length} of {diff.items.length} changes
            </span>
          </div>
        )}
        {diff.hasChanges && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-panel2/50 px-4 py-2">
            <span className={cn(chromeText.xs, 'text-ink2')}>Bulk choice</span>
            <div className="flex flex-wrap items-center gap-1.5">
              <Btn
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setChoices(defaultMergeChoices(diff))}
              >
                Reset choices
              </Btn>
              <Btn type="button" variant="ghost" size="sm" onClick={() => setAll('local')}>
                Keep all mine
              </Btn>
              <Btn type="button" variant="ghost" size="sm" onClick={() => setAll('remote')}>
                Take all server
              </Btn>
            </div>
          </div>
        )}

        <div className="flex-1 overflow-y-auto px-4 py-3">
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {visible.map((item) => {
              const selected = choices[item.key] ?? 'remote';
              return (
                <li
                  key={item.key}
                  className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 p-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-sm font-medium text-ink">{item.title}</span>
                      <Chip
                        tone={
                          item.status === 'modified'
                            ? 'warn'
                            : item.status === 'local-only'
                              ? 'good'
                              : 'muted'
                        }
                      >
                        {STATUS_LABEL[item.status]}
                      </Chip>
                    </div>
                    <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>{item.summary}</p>
                  </div>
                  <div
                    role="group"
                    aria-label={`Resolution for ${item.title}`}
                    className="flex shrink-0 flex-wrap gap-1"
                  >
                    {optionsFor(item).map((opt) => {
                      const active = selected === opt.id;
                      return (
                        <Btn
                          key={opt.id}
                          type="button"
                          size="sm"
                          variant={active ? 'primary' : 'ghost'}
                          aria-pressed={active}
                          onClick={() => setChoice(item.key, opt.id)}
                        >
                          {opt.label}
                        </Btn>
                      );
                    })}
                  </div>
                </li>
              );
            })}
          </ul>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-edge bg-panel2/40 px-4 py-3">
          <Btn type="button" variant="ghost" size="sm" onClick={onKeepCopy}>
            <CopyPlusIcon aria-hidden="true" className="size-3.5" />
            Save as copy instead
          </Btn>
          <div className="flex items-center gap-2">
            <Btn type="button" variant="ghost" size="sm" onClick={onClose}>
              Cancel
            </Btn>
            <Btn
              type="button"
              variant="primary"
              size="sm"
              onClick={() => onApply(applyMergeChoices(local, remote, choices))}
            >
              <CheckIcon aria-hidden="true" className="size-3.5" />
              Apply merge
            </Btn>
          </div>
        </div>
      </div>
    </div>
  );
}
