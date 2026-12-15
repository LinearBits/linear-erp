import { chunk, type RowIssue } from './importPlan';

/**
 * Runs an import the way linear-erp's wizard does: an `ImportHistory` row is
 * opened pending, moved in progress, updated after every batch, and closed
 * completed, partial or failed with the error log. `bulk-create` saves a
 * batch whole or not at all, so when the server refuses one row of a batch
 * the batch is retried row by row and only the refused rows are lost.
 */

export interface ImportApi {
  readonly createHistory: (data: Record<string, unknown>) => Promise<{ readonly id?: unknown }>;
  readonly updateHistory: (id: string, data: Record<string, unknown>) => Promise<unknown>;
  /** `POST /entities/<E>/bulk-create`; resolves with the created records. */
  readonly bulkCreate: (
    items: readonly Record<string, unknown>[],
  ) => Promise<readonly { readonly id?: unknown }[]>;
  readonly createOne: (item: Record<string, unknown>) => Promise<{ readonly id?: unknown }>;
  /** Whether an error is the server refusing the data (4xx), not an outage. */
  readonly isRowRefusal: (err: unknown) => boolean;
}

export interface ImportJob {
  readonly entity: string;
  readonly entityLabel: string;
  readonly fileName: string;
  /** Every data row in the file, valid or not. */
  readonly totalRows: number;
  readonly records: readonly Record<string, unknown>[];
  readonly lines: readonly number[];
  /** Rows the wizard already refused (empty required cells, bad numbers). */
  readonly issues: readonly RowIssue[];
  readonly batchSize?: number | undefined;
}

export interface ImportProgress {
  readonly processed: number;
  readonly total: number;
  readonly created: number;
  readonly failed: number;
}

type ImportStatus = 'completed' | 'partial' | 'failed';

export interface ImportResult {
  readonly historyId: string;
  readonly status: ImportStatus;
  readonly created: number;
  readonly createdIds: readonly string[];
  /** Rows left out: an outage loses every row of its batch under one error. */
  readonly failed: number;
  readonly errors: readonly { readonly line: number | string; readonly message: string }[];
}

function message(err: unknown): string {
  return err instanceof Error && err.message ? err.message : 'The server refused it.';
}

function idOf(record: { readonly id?: unknown }): string | null {
  return typeof record.id === 'string' && record.id ? record.id : null;
}

export async function runImport(
  job: ImportJob,
  api: ImportApi,
  onProgress?: (progress: ImportProgress) => void,
  now: () => Date = () => new Date(),
): Promise<ImportResult> {
  const batchSize = Math.max(1, Math.min(job.batchSize ?? 100, 500));
  const batches = chunk(job.records, batchSize);
  let historyId = '';
  try {
    const history = await api.createHistory({
      import_type: job.entity.toLowerCase(),
      entity_label: job.entityLabel,
      file_name: job.fileName,
      import_date: now().toISOString(),
      total_records: job.totalRows,
      status: 'pending',
      successful_records: 0,
      failed_records: 0,
      processed_records: 0,
      progress_percentage: 0,
    });
    historyId = typeof history.id === 'string' ? history.id : '';
  } catch {
    // Users with <entity>:create but without importhistory:create still import rows cleanly.
  }
  const errors: { line: number | string; message: string }[] = job.issues.map((i) => ({
    line: i.line,
    message: i.message,
  }));
  let failed = errors.length;
  const update = async (data: Record<string, unknown>) => {
    if (!historyId) return;
    try {
      await api.updateHistory(historyId, data);
    } catch {
      // The record keeps the last progress it took; the import itself goes on.
    }
  };

  if (job.records.length === 0) {
    await update({
      status: 'failed',
      failed_records: failed,
      error_log: JSON.stringify(errors),
      completed_at: now().toISOString(),
    });
    return { historyId, status: 'failed', created: 0, createdIds: [], failed, errors };
  }

  await update({
    status: 'in_progress',
    started_at: now().toISOString(),
    total_batches: batches.length,
  });
  const createdIds: string[] = [];
  let created = 0;
  let processed = 0;
  for (let b = 0; b < batches.length; b++) {
    const batch = batches[b]!;
    const offset = b * batchSize;
    try {
      const results = await api.bulkCreate(batch);
      created += results.length || batch.length;
      for (const r of results) {
        const id = idOf(r);
        if (id) createdIds.push(id);
      }
    } catch (err) {
      if (api.isRowRefusal(err)) {
        for (let r = 0; r < batch.length; r++) {
          try {
            const one = await api.createOne(batch[r]!);
            created++;
            const id = idOf(one);
            if (id) createdIds.push(id);
          } catch (rowErr) {
            failed++;
            errors.push({
              line: job.lines[offset + r] ?? `Batch ${b + 1}`,
              message: message(rowErr),
            });
          }
        }
      } else {
        failed += batch.length;
        errors.push({
          line: `Rows ${job.lines[offset] ?? '?'}–${job.lines[offset + batch.length - 1] ?? '?'}`,
          message: message(err),
        });
      }
    }
    processed += batch.length;
    onProgress?.({ processed, total: job.records.length, created, failed });
    await update({
      processed_records: processed,
      successful_records: created,
      failed_records: failed,
      progress_percentage: Math.round((processed / job.records.length) * 100),
      current_batch: b + 1,
    });
  }

  const status: ImportStatus =
    errors.length === 0 ? 'completed' : created > 0 ? 'partial' : 'failed';
  await update({
    status,
    completed_at: now().toISOString(),
    successful_records: created,
    failed_records: failed,
    error_log: JSON.stringify(errors),
    metadata: { created_ids: createdIds, created_count: created },
  });
  return { historyId, status, created, createdIds, failed, errors };
}
