import { useState } from 'react';
import { cn, focusRing, Notice } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { ScenarioTest } from './ScenarioTest';
import type { LockedTable } from './useTableDraft';

/**
 * A saved decision table the grid has no way to show (a column computes its
 * value, or it is more than one table): the document as it is stored, why it is not in the
 * grid, and a scenario to evaluate it with. Nothing here edits the table.
 */
export function StoredTableView({
  locked,
  onServerEvaluate,
}: {
  readonly locked: LockedTable;
  readonly onServerEvaluate?: ((input: Record<string, unknown>) => Promise<unknown>) | undefined;
}) {
  const [testInput, setTestInput] = useState('{\n}');
  return (
    <ErpStack tight>
      <Notice
        badge="Read only"
        badgeTone="warning"
        title="This table cannot be edited in the grid"
        description={`It is shown as stored, and nothing here changes it: ${locked.reason}. The grid edits one table whose columns are plain fields.`}
      />
      <pre
        tabIndex={0}
        role="region"
        aria-label="Stored decision table"
        className={cn(
          focusRing,
          'max-h-96 overflow-auto rounded-[var(--radius)] border border-edge bg-panel p-2 font-mono text-xs text-ink2',
        )}
      >
        {JSON.stringify(locked.content, null, 2)}
      </pre>
      <ScenarioTest
        value={testInput}
        onChange={setTestInput}
        summary="Scenario result"
        preview="// Evaluate on the server to see the result"
        onServerEvaluate={onServerEvaluate}
      />
    </ErpStack>
  );
}
