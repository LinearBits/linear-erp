import { formatList } from '@erp/kit/format';
import { addAttachment } from '@erp-platform/api/attachments';

export async function saveExpenseReceipts(
  id: unknown,
  files: readonly File[],
  key: string,
): Promise<string | null> {
  if (typeof id !== 'string') return null;
  const lost: string[] = [];
  for (const [i, file] of files.entries()) {
    try {
      await addAttachment('Expense', id, file, { kind: 'receipt', uploadId: `${key}-${i}` });
    } catch {
      lost.push(file.name);
    }
  }

  return lost.length
    ? `The expense is booked, but ${formatList(lost)} was not kept with it. Open the expense to add it again.`
    : null;
}
