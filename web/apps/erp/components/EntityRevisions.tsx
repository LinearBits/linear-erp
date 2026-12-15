import { useState } from 'react';
import { ChevronDown, ChevronRight, History } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { JsonFormatter } from './JsonFormatter';
import { TimestampInfo } from './TimestampInfo';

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

  const revisions = useErpResource(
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
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className={cn(
          chromeText.xs,
          'flex w-full items-center gap-1.5 font-semibold tracking-wide text-ink2 uppercase hover:text-ink',
        )}
      >
        {open ? (
          <ChevronDown className="size-3.5" aria-hidden="true" />
        ) : (
          <ChevronRight className="size-3.5" aria-hidden="true" />
        )}
        <History className="size-3.5" aria-hidden="true" />
        Revision history {open && !revisions.loading ? `(${rows.length})` : ''}
      </button>

      {open && (
        <div className="mt-2">
          {revisions.loading && rows.length === 0 ? (
            <p className={cn(chromeText.xs, 'text-ink3')}>Loading revisions…</p>
          ) : revisions.error && rows.length === 0 ? (
            <p className={cn(chromeText.xs, 'text-bad')} role="alert">
              Revisions could not be loaded: {revisions.error}
            </p>
          ) : rows.length === 0 ? (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              No saved revisions recorded for this record yet.
            </p>
          ) : (
            <ul className="flex flex-col gap-2">
              {rows.map((rev) => {
                const id = String(rev.id ?? '');
                const changed = Array.isArray(rev['changed_fields'])
                  ? (rev['changed_fields'] as string[])
                  : [];
                const expanded = expandedId === id;
                return (
                  <li
                    key={id}
                    className="rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2"
                  >
                    <div className="flex items-center justify-between gap-2">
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
                          type="button"
                          onClick={() => setExpandedId(expanded ? null : id)}
                          className={cn(chromeText.xs, 'text-[var(--eh-ink)] hover:underline')}
                        >
                          {expanded ? 'Hide diff' : 'Diff'}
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
                      <div className="mt-2 grid gap-2 sm:grid-cols-2">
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
