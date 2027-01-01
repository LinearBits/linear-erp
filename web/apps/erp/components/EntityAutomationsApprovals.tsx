import { PlusIcon, UserCheckIcon } from 'lucide-react';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { humanize } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { AutomationAccess } from './automationAccess';
import {
  APPROVED_RECORDS,
  approvalChainPath,
  fetchApprovalChains,
  newApprovalChainPath,
  type ApprovalChainEntry,
} from './automationIndex';
import { withArticle } from './automationWords';
import { ButtonLink } from './ButtonLink';
import { LogicFlowInlineLink } from './LogicFlowButton';
import {
  AutomationList,
  AutomationNote,
  AutomationRead,
  AutomationRow,
  AutomationSection,
  OnOffChip,
} from './EntityAutomationsParts';

export const CHAINS_KEY = `${RECORD_AUTOMATION_KEY}chains:`;

/** What a chain measures a record by, where it is not money. */
const UNITS: Readonly<Record<string, string>> = { leave_request: 'day', timesheet: 'hour' };

function rangeWords({ recordType, from, upTo }: ApprovalChainEntry): string {
  const unit = UNITS[recordType];
  const amount = (value: number) => (unit ? countOf(value, unit) : formatCount(value));
  if (from !== null && upTo !== null) return `From ${amount(from)} up to ${amount(upTo)}`;
  if (from !== null) return `From ${amount(from)}`;
  return upTo === null ? 'Whatever the amount' : `Up to ${amount(upTo)}`;
}

export function ApprovalChainRow({
  chain,
  named = false,
}: {
  readonly chain: ApprovalChainEntry;
  /** Says what the chain approves, where the list holds several kinds. */
  readonly named?: boolean | undefined;
}) {
  return (
    <AutomationRow
      over={named ? `Approves ${withArticle(humanize(chain.recordType).toLowerCase())}` : undefined}
      title={chain.name}
      chip={<OnOffChip on={chain.active} />}
      note={`${rangeWords(chain)}, in ${countOf(chain.steps, 'step')}`}
      actions={
        <ButtonLink
          size="xs"
          to={approvalChainPath(chain.id)}
          aria-label={`Open ${chain.name}`}
          icon={<UserCheckIcon className="size-3" aria-hidden="true" />}
        >
          Open
        </ButtonLink>
      }
    />
  );
}

/** Who approves records of a type; nothing for a type no chain can approve. */
export function ApprovalsSection({
  entity,
  records,
  access,
}: {
  readonly entity: string;
  /** The records in words: "sales orders". */
  readonly records: string;
  readonly access: AutomationAccess;
}) {
  const kinds = APPROVED_RECORDS[entity];
  const chains = useErpResource(
    kinds && access.chains ? `${CHAINS_KEY}${kinds.join(',')}` : null,
    (signal) => fetchApprovalChains(signal, kinds),
  );
  if (!kinds || !access.chains) return null;
  return (
    <AutomationSection
      title="Approval chains"
      count={chains.data?.length}
      action={
        access.createChains && (
          <ButtonLink
            size="xs"
            to={newApprovalChainPath()}
            icon={<PlusIcon className="size-3" aria-hidden="true" />}
          >
            Add an approval chain
          </ButtonLink>
        )
      }
    >
      <AutomationRead what="Approval chains" read={chains}>
        {(list) =>
          list.length === 0 ? (
            <AutomationNote>
              {`No chain covers ${records}. The built-in rule “`}
              <LogicFlowInlineLink
                target={{
                  kind: 'rule',
                  id: 'approval.route',
                  title: 'Approval routing',
                }}
              >
                Approval routing
              </LogicFlowInlineLink>
              {`” says who approves one.`}
            </AutomationNote>
          ) : (
            <AutomationList label="Approval chains">
              {list.map((chain) => (
                <ApprovalChainRow key={chain.id} chain={chain} named={kinds.length > 1} />
              ))}
            </AutomationList>
          )
        }
      </AutomationRead>
    </AutomationSection>
  );
}
