export function confirmedTransactionId(
  result: Record<string, unknown> | null,
  kind: 'sale' | 'return',
): string {
  const id = result?.[kind === 'sale' ? 'sale_id' : 'return_id'];
  if (result?.['success'] === false || typeof id !== 'string' || !id.trim()) {
    throw new Error(
      `The server did not confirm the ${kind}. Retry the same transaction to check its result.`,
    );
  }
  return id.trim();
}
