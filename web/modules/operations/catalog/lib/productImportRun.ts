import type {
  ProductImportItemPayload,
  ProductImportResult,
  ProductImportRowOutcome,
} from './productImport';

/** Each product takes the server some 50 ms, and one request at most 60 s. */
export const IMPORT_BATCH = 100;
export const IMPORT_TIMEOUT_MS = 65_000;

/**
 * Imports a file of any length, a batch at a time. A batch that fails ends the
 * run with its `error`; what came before it is imported and in `result`, and
 * the rows of that batch and after it have no outcome.
 */
export async function runProductImport(
  items: readonly ProductImportItemPayload[],
  send: (batch: readonly ProductImportItemPayload[]) => Promise<ProductImportResult>,
  onProgress: (done: number) => void,
): Promise<{ readonly result: ProductImportResult; readonly error: unknown }> {
  const answers: ProductImportResult[] = [];
  const rows: ProductImportRowOutcome[] = [];
  const firstRow = new Map<string, number>();
  let error: unknown = null;
  for (let start = 0; start < items.length; start += IMPORT_BATCH) {
    onProgress(start);
    const batch: number[] = [];
    // The server compares the SKUs of one batch; a repeat in a later batch
    // would update the product the first one made.
    items.slice(start, start + IMPORT_BATCH).forEach((item, i) => {
      const row = start + i + 1;
      const sku = item.sku?.trim() ?? '';
      const first = sku ? firstRow.get(sku.toLowerCase()) : undefined;
      if (first === undefined) {
        if (sku) firstRow.set(sku.toLowerCase(), row);
        batch.push(row);
        return;
      }
      rows.push({
        row,
        name: item.name,
        sku,
        action: 'error',
        error: `duplicate SKU "${sku}" in upload (already on row ${first})`,
      });
    });
    if (batch.length === 0) continue;
    try {
      const answer = await send(batch.map((row) => items[row - 1]!));
      answers.push(answer);
      rows.push(...answer.rows.map((r) => ({ ...r, row: batch[r.row - 1] ?? r.row })));
    } catch (err) {
      error = err;
      break;
    }
  }
  const sum = (key: 'created' | 'updated' | 'skipped' | 'failed' | 'stock_lines_posted') =>
    answers.reduce((total, answer) => total + (answer[key] ?? 0), 0);
  const answered = answers.reduce((total, answer) => total + answer.rows.length, 0);
  return {
    error,
    result: {
      dry_run: answers[0]?.dry_run ?? false,
      total: rows.length,
      created: sum('created'),
      updated: sum('updated'),
      skipped: sum('skipped'),
      failed: sum('failed') + rows.length - answered,
      stock_lines_posted: sum('stock_lines_posted'),
      categories_created: [...new Set(answers.flatMap((a) => a.categories_created ?? []))],
      rows: rows.sort((a, b) => a.row - b.row),
    },
  };
}
