import { useState } from 'react';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpEntityAction } from '@erp/kit/entity';
import { matchTerms } from '@erp/kit/termSearch';
import { CopyButton } from './CopyButton';
import { SearchField } from './HubParts';

export function RecordActionReview({
  title,
  actions,
  busy,
  onPreview,
}: {
  readonly title: string;
  readonly actions: readonly ErpEntityAction[];
  readonly busy: boolean;
  readonly onPreview: (action: ErpEntityAction) => void;
}) {
  const [query, setQuery] = useState('');
  const matches = matchTerms(query);
  const visible = actions.filter((action) =>
    matches(
      action.label,
      action.confirm ?? '',
      action.input?.label ?? '',
      action.reason?.label ?? '',
    ),
  );
  return (
    <details className="my-2 rounded-md border border-edge p-2">
      <summary className="cursor-pointer text-sm font-medium text-ink">
        Review available actions ({actions.length})
      </summary>
      <div className="mt-2 flex flex-col gap-2">
        <SearchField
          label="Find a record action"
          value={query}
          onChange={setQuery}
          placeholder="Search actions or required inputs"
        />
        {visible.length === 0 && <p role="status">No matching actions</p>}
        {visible.map((action) => {
          const summary = [
            title,
            action.label,
            action.confirm,
            action.input?.label,
            action.reason?.label,
          ]
            .filter(Boolean)
            .join('\n');
          return (
            <div key={action.id} className="flex flex-wrap items-center gap-2">
              <Btn variant="quiet" disabled={busy} onClick={() => onPreview(action)}>
                Preview {action.label}
              </Btn>
              <CopyButton value={summary} label={`Copy ${action.label} summary`} />
            </div>
          );
        })}
      </div>
    </details>
  );
}
