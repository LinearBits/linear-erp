import { useMemo, useState } from 'react';
import { AuditDiffViewer, Chip, chromeText, cn, Sheet } from '@linearbits/sdk/ui';
import { TwoOptionToggle } from '@erp/components/studio/forms/TwoOptionToggle';
import type { WorkflowRevision } from '../lib/workflowApi';
import { JsonBlock } from '../components/JsonBlock';

export interface JsonDiffLine {
  readonly path: string;
  readonly kind: 'added' | 'removed' | 'changed';
  readonly before?: string;
  readonly after?: string;
}

function collectDiffLines(
  before: unknown,
  after: unknown,
  prefix: string,
  out: JsonDiffLine[],
): void {
  if (JSON.stringify(before) === JSON.stringify(after)) return;
  const isObj = (v: unknown): v is Record<string, unknown> =>
    v !== null && typeof v === 'object' && !Array.isArray(v);
  if (isObj(before) && isObj(after)) {
    const keys = [...new Set([...Object.keys(before), ...Object.keys(after)])].sort();
    for (const k of keys) {
      const next = prefix ? `${prefix}.${k}` : k;
      if (!(k in before)) {
        out.push({ path: next, kind: 'added', after: JSON.stringify(after[k]) });
      } else if (!(k in after)) {
        out.push({ path: next, kind: 'removed', before: JSON.stringify(before[k]) });
      } else {
        collectDiffLines(before[k], after[k], next, out);
      }
    }
    return;
  }
  out.push({
    path: prefix || '(root)',
    kind: 'changed',
    before: JSON.stringify(before),
    after: JSON.stringify(after),
  });
}

/** Computes a flat list of added, removed, and changed JSON paths between two snapshots. */
export function diffRevisionContent(before: unknown, after: unknown): JsonDiffLine[] {
  const out: JsonDiffLine[] = [];
  collectDiffLines(before ?? {}, after ?? {}, '', out);
  return out;
}

export function LogicRevisionDiffSheet({
  revision,
  baseline,
  baselineLabel,
  onClose,
}: {
  readonly revision: WorkflowRevision | null;
  readonly baseline: unknown;
  readonly baselineLabel: string;
  readonly onClose: () => void;
}) {
  const [diffMode, setDiffMode] = useState<'fields' | 'lines'>('fields');
  const diffs = useMemo(
    () => (revision ? diffRevisionContent(baseline, revision.content) : []),
    [revision, baseline],
  );

  return (
    <Sheet
      open={revision !== null}
      onClose={onClose}
      title={
        revision ? `Compare v${revision.version} against ${baselineLabel}` : 'Compare revision'
      }
      subtitle="Inspect snapshot changes before restoring or publishing."
    >
      {revision && (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <Chip tone={diffs.length === 0 ? 'good' : 'warn'} icon={null}>
              {diffs.length === 0
                ? 'No structural differences'
                : `${diffs.length} ${diffs.length === 1 ? 'change' : 'changes'}`}
            </Chip>
            <TwoOptionToggle
              options={[
                { value: 'fields', label: 'Fields' },
                { value: 'lines', label: 'Line diff' },
              ]}
              activeOption={diffMode}
              optionWidth={70}
              ariaLabel="Comparison view mode"
              onChange={(next) => setDiffMode(next === 'lines' ? 'lines' : 'fields')}
            />
          </div>
          {diffMode === 'lines' ? (
            <AuditDiffViewer
              title={`v${revision.version} vs ${baselineLabel}`}
              original={JSON.stringify(baseline ?? {}, null, 2)}
              modified={JSON.stringify(revision.content ?? {}, null, 2)}
              beforeLabel={baselineLabel}
              afterLabel={`v${revision.version}`}
            />
          ) : (
            diffs.length > 0 && (
              <ul
                aria-label="Revision differences"
                className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
              >
                {diffs.slice(0, 60).map((d) => (
                  <li key={`${d.kind}:${d.path}`} className="flex flex-col gap-0.5 px-3 py-2">
                    <div className="flex items-center justify-between gap-2">
                      <span className={cn(chromeText.xs, 'font-mono font-medium text-ink')}>
                        {d.path}
                      </span>
                      <Chip
                        tone={d.kind === 'added' ? 'good' : d.kind === 'removed' ? 'bad' : 'warn'}
                        icon={null}
                      >
                        {d.kind}
                      </Chip>
                    </div>
                    {d.before !== undefined && (
                      <span className={cn(chromeText.xs, 'truncate font-mono text-bad')}>
                        - {d.before}
                      </span>
                    )}
                    {d.after !== undefined && (
                      <span className={cn(chromeText.xs, 'truncate font-mono text-good')}>
                        + {d.after}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            )
          )}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <JsonBlock label={baselineLabel} value={baseline ?? {}} />
            <JsonBlock label={`v${revision.version}`} value={revision.content ?? {}} />
          </div>
        </div>
      )}
    </Sheet>
  );
}
