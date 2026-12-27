import type { PlatformOperations, PlatformOperationsBacklog } from './api/platformOpsApi';
import { formatDateTime } from '@erp/kit/format';
import { ErpPanel } from './ui';

const LATE_EVENT_SECONDS = 5 * 60;
const NAMED = 5;

interface Problem {
  readonly key: string;
  readonly title: string;
  readonly advice: string;
  readonly backlog?: PlatformOperationsBacklog;
}

function plural(count: number, one: string, many: string) {
  return `${count.toLocaleString()} ${count === 1 ? one : many}`;
}

function problems(ops: PlatformOperations): Problem[] {
  const found: Problem[] = [];
  if (ops.deadLetters.count > 0) {
    found.push({
      key: 'dead-letters',
      title: `${plural(ops.deadLetters.count, 'follow-up step', 'follow-up steps')} failed for good`,
      advice:
        'The record is saved, but what should have happened next did not. Replay it on the DLQ tab.',
      backlog: ops.deadLetters,
    });
  }
  if (ops.journalRequests.count > 0) {
    found.push({
      key: 'journals',
      title: `${plural(ops.journalRequests.count, 'journal has', 'journals have')} waited over an hour`,
      advice:
        'The books refuse them, often because a period is closed or an account is missing. The workspace can fix the cause and retry on its Period close page.',
      backlog: ops.journalRequests,
    });
  }
  if (ops.failedJobs.count > 0) {
    found.push({
      key: 'jobs',
      title: `${plural(ops.failedJobs.count, 'scheduled job', 'scheduled jobs')} failed`,
      advice: 'Open the job below to read the error and run it again.',
      backlog: ops.failedJobs,
    });
  }
  if (ops.oldestEventSeconds > LATE_EVENT_SECONDS) {
    found.push({
      key: 'late-events',
      title: `Follow-up steps are ${plural(Math.round(ops.oldestEventSeconds / 60), 'minute', 'minutes')} behind`,
      advice: 'They normally run within seconds. Check that the outbox worker below is running.',
    });
  }
  if (ops.auditRowsLost > 0) {
    found.push({
      key: 'audit',
      title: `${plural(ops.auditRowsLost, 'audit entry was', 'audit entries were')} lost since this server started`,
      advice: 'The database refused them. The server log has the reason.',
    });
  }
  if (ops.backup?.late) {
    const { lastGoodAt, lastError, limitHours } = ops.backup;
    found.push({
      key: 'backup',
      title: lastGoodAt
        ? `The newest good backup is from ${formatDateTime(lastGoodAt)}`
        : 'There is no backup of this database',
      advice: `It should be less than ${plural(limitHours, 'hour', 'hours')} old. ${lastError ? `The last try failed: ${lastError}.` : 'No later backup has reported to this server.'}`,
    });
  }
  if (ops.unavailable?.length) {
    found.push({
      key: 'unavailable',
      title: 'Some checks could not be read',
      advice: `Not checked: ${ops.unavailable.map((name) => name.replaceAll('_', ' ')).join(', ')}.`,
    });
  }
  return found;
}

/** Work that has stopped in some workspace until a person acts. */
export function PlatformOperationsPanel({ operations }: { operations: PlatformOperations }) {
  const found = problems(operations);
  return (
    <ErpPanel title="Waiting for a person">
      {found.length === 0 ? (
        <p className="p-3 text-sm text-ink3">Nothing is stuck in any workspace.</p>
      ) : (
        <ul className="divide-y divide-edge">
          {found.map(({ key, title, advice, backlog }) => (
            <li key={key} className="space-y-1 p-3 text-sm">
              <p className="font-medium text-warn">{title}</p>
              <p className="text-ink3">{advice}</p>
              {!!backlog?.items?.length && (
                <ul className="space-y-0.5 text-xs text-ink2 [overflow-wrap:anywhere]">
                  {backlog.items.slice(0, NAMED).map((item) => (
                    <li key={item.id}>
                      {item.label} · {formatDateTime(item.since)}
                    </li>
                  ))}
                  {backlog.count > NAMED && (
                    <li>and {(backlog.count - NAMED).toLocaleString()} more</li>
                  )}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
    </ErpPanel>
  );
}
