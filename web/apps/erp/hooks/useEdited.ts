import { useState } from 'react';

/** Whether a panel's values (plain data: spread a Set) differ from when it opened, for its `Sheet`'s `dirty`. */
export function useEdited(...values: readonly unknown[]): boolean {
  const now = JSON.stringify(values);
  const [opened] = useState(now);
  return now !== opened;
}
