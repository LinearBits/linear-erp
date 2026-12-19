import { useId, useRef, useState } from 'react';
import { ChevronDownIcon, ChevronRightIcon, HistoryIcon } from 'lucide-react';
import {
  AlertError,
  AuditDiffViewer,
  Chip,
  chromeText,
  cn,
  focusRing,
  Skeleton,
  type DiffFieldEntry,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useReviewResource } from './useReviewResource';
import { JsonFormatter } from './JsonFormatter';
import { TwoOptionToggle } from './studio/forms/TwoOptionToggle';
import { TimestampInfo } from './TimestampInfo';

function buildRevisionDiffFields(previousData: unknown, newData: unknown): DiffFieldEntry[] {
  const prev =
    previousData && typeof previousData === 'object' && !Array.isArray(previousData)
      ? (previousData as Record<string, unknown>)
      : {};
  const next =
    newData && typeof newData === 'object' && !Array.isArray(newData)
      ? (newData as Record<string, unknown>)
      : {};
  const keys = [...new Set([...Object.keys(prev), ...Object.keys(next)])].sort();
  return keys.map((key) => ({ path: key, label: key, before: prev[key], after: next[key] }));
}

/**
 * Chronological record revision trail (`EntityRevisions`), embedded inside the
 * EntityTablePage detail sheet so any record's edits, changed fields, and
 * before/after values can be inspected inline.
 */
export function EntityRevisionsPanel({
  entity,
  recordId,
}: {
  readonly entity: string;
  readonly recordId: string;
}) {
  const [open, setOpen] = useState(false);
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [viewMode, setViewMode] = useState<'diff' | 'json'>('diff');
  const panelId = useId();
  const trigger = useRef<HTMLButtonElement>(null);

  const revisions = useReviewResource(
    open ? `entity:${entity}:revisions:${recordId}` : null,
    (signal) =>
      erpRequest(
        `/api/v1/entities/${encodeURIComponent(entity)}/${encodeURIComponent(recordId)}/revisions`,
        { signal },
      ).then((raw) => {
        const items = unwrapData<{ readonly items?: unknown } | null>(raw)?.items;
        const list = Array.isArray(items) ? (items as ErpRecord[]) : [];
        return [...list].sort((a, b) =>
          String(b['created_at'] ?? '').localeCompare(String(a['created_at'] ?? '')),
        );
      }),
  );

  const rows = revisions.data ?? [];

  return (
    <section className="mt-4 border-t border-edge pt-3" aria-label="Revision history">
      <button
        tabIndex={0}
        ref={trigger}
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        className={cn(
          chromeText.sm,
          focusRing,
          'flex min-h-9 w-full items-center gap-1.5 font-medium text-ink2 hover:text-ink',
        )}
      >
        {open ? (
          <ChevronDownIcon className="size-3.5" aria-hidden="true" />
        ) : (
          <ChevronRightIcon className="size-3.5" aria-hidden="true" />
        )}
        <HistoryIcon className="size-3.5" aria-hidden="true" />
        Revision history {open && revisions.data ? `(${rows.length})` : ''}
      </button>

      {open && (
        <div id={panelId} className="mt-1 min-w-0" aria-busy={revisions.loading}>
          {revisions.error && (
            <AlertError
              className="mb-2"
              subject="Could not load revision history"
              error={revisions.error}
              description="Retry loading saved revisions for this record."
              actions={
                <button
                  tabIndex={0}
                  type="button"
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'min-h-8 rounded border border-edge bg-surface-100 px-2.5 font-medium text-ink hover:bg-panel2',
                  )}
                  onClick={() => {
                    trigger.current?.focus();
                    revisions.reload();
                  }}
                >
                  Try again
                </button>
              }
            />
          )}
          {revisions.loading && !revisions.data ? (
            <div role="status" aria-label="Loading revisions" className="flex flex-col gap-2 py-3">
              <Skeleton className="h-3.5 w-1/2" />
              <Skeleton className="h-3.5 w-3/4" />
            </div>
          ) : !revisions.data ? null : rows.length === 0 ? (
            <p className={cn(chromeText.sm, 'flex items-center gap-2 py-3 text-ink3')}>
              <HistoryIcon className="size-4" aria-hidden="true" />
              No saved revisions yet.
            </p>
          ) : (
            <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge">
              {rows.map((rev, index) => {
                const id = String(rev.id ?? index);
                const diffId = `${panelId}-diff-${index}`;
                const changed = Array.isArray(rev['changed_fields'])
                  ? (rev['changed_fields'] as string[])
                  : [];
                const expanded = expandedId === id;
                return (
                  <li key={id} className="min-w-0 px-3 py-2 [overflow-wrap:anywhere]">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className={cn(chromeText.xs, 'font-medium text-ink')}>
                        {rev['created_at'] ? (
                          <TimestampInfo value={rev['created_at']} displayAs="relative" />
                        ) : (
                          'Revision'
                        )}
                      </span>
                      <div className="flex items-center gap-1">
                        {rev['is_rollback'] === true && (
                          <Chip tone="warn" icon={null}>
                            Rollback
                          </Chip>
                        )}
                        <button
                          tabIndex={0}
                          type="button"
                          aria-expanded={expanded}
                          aria-controls={expanded ? diffId : undefined}
                          onClick={() => setExpandedId(expanded ? null : id)}
                          className={cn(
                            chromeText.xs,
                            focusRing,
                            'min-h-8 rounded border border-edge px-2 text-ink hover:bg-panel2',
                          )}
                        >
                          {expanded ? 'Hide changes' : 'View changes'}
                          <span className="sr-only"> for revision {rows.length - index}</span>
                        </button>
                      </div>
                    </div>
                    {changed.length > 0 && (
                      <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
                        Changed: <span className="font-mono">{changed.join(', ')}</span>
                      </p>
                    )}
                    {String(rev['edit_reason'] ?? '') && (
                      <p className={cn(chromeText.xs, 'mt-0.5 text-ink2')}>
                        Reason: {String(rev['edit_reason'])}
                      </p>
                    )}
                    {expanded && (
                      <div id={diffId} className="mt-2 space-y-2">
                        <div className="flex items-center justify-end">
                          <TwoOptionToggle
                            options={[
                              { value: 'diff', label: 'Diff' },
                              { value: 'json', label: 'JSON' },
                            ]}
                            activeOption={viewMode}
                            optionWidth={56}
                            ariaLabel="Revision view mode"
                            onChange={(next) => setViewMode(next === 'json' ? 'json' : 'diff')}
                          />
                        </div>
                        {viewMode === 'diff' ? (
                          <AuditDiffViewer
                            title="Field changes"
                            fields={buildRevisionDiffFields(rev['previous_data'], rev['new_data'])}
                            beforeLabel="Before"
                            afterLabel="After"
                          />
                        ) : (
                          <div className="grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(min(100%,16rem),1fr))]">
                            <JsonFormatter
                              value={rev['previous_data'] ?? {}}
                              label="Before"
                              maxHeightClass="max-h-40"
                            />
                            <JsonFormatter
                              value={rev['new_data'] ?? {}}
                              label="After"
                              maxHeightClass="max-h-40"
                            />
                          </div>
                        )}
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}
