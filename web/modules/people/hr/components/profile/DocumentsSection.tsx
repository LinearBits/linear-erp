import { useState } from 'react';
import { Link } from 'react-router-dom';
import { FileTextIcon, PlusIcon, ScrollTextIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { ButtonLink } from '@erp/components/ButtonLink';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSection } from '@erp/components/PageKit';
import { useErpCan } from '@erp/hooks/useErpSession';
import { employeeListLink, recordLink } from '../../lib/links';
import { daysUntil, dueLabel, type StaffContract } from '../../lib/staffDocuments';
import { AddDocumentSheet } from '../documents/AddDocumentSheet';
import { DocumentRows } from '../documents/DocumentRows';
import { useStaffContracts, useStaffDocuments } from '../documents/useStaffDocuments';
import { ListSkeleton } from '../hub/PersonLine';

function ContractRow({
  contract,
  today,
}: {
  readonly contract: StaffContract;
  readonly today: string;
}) {
  const left = contract.ends ? daysUntil(contract.ends, today) : null;
  const running = (!contract.starts || contract.starts <= today) && (left === null || left >= 0);
  return (
    <li className="flex flex-wrap items-center gap-2 py-1.5">
      <span className="min-w-0 flex-1">
        <Link
          to={recordLink('contracts', contract.id)}
          className={cn(
            chromeText.sm,
            focusRing,
            'block truncate font-medium text-ink hover:underline',
          )}
        >
          {contract.label}
        </Link>
        <span className={cn(chromeText.xs, 'block text-ink3')}>
          {`${contract.starts ? dayMediumLabel(contract.starts) : 'No start'} to ${
            contract.ends ? dayMediumLabel(contract.ends) : 'no end date'
          }`}
        </span>
      </span>
      {running && contract.ends && left !== null && left <= 60 ? (
        <StatusChip option={dueLabel(left, contract.ends)} />
      ) : (
        <StatusChip
          option={
            running
              ? { value: 'running', label: 'Current', tone: 'good' }
              : left !== null && left < 0
                ? { value: 'ended', label: 'Ended', tone: 'neutral' }
                : { value: 'later', label: 'Not started', tone: 'accent' }
          }
        />
      )}
    </li>
  );
}

/** The profile's Documents tab: identity papers and permits, and employment contracts. */
export function DocumentsSection({ employeeId }: { readonly employeeId: string }) {
  const can = useErpCan();
  const today = localIsoDay();
  const [adding, setAdding] = useState<string | null>(null);
  const documents = useStaffDocuments(employeeId);
  const contracts = useStaffContracts(can('employmentcontract:view') ? employeeId : null);
  return (
    <ErpStack>
      <ErpSection
        title="Documents"
        description="Identity papers, permits and certificates, with their scans. Reminders go out before one runs out."
        count={documents.data?.length}
        padded
        actions={
          <>
            <SeeAll to={employeeListLink('hr', 'documents', employeeId)}>Open the list</SeeAll>
            {can('employeedocument:create') && (
              <Btn
                size="xs"
                variant="primary"
                icon={<PlusIcon className="size-3" />}
                onClick={() => setAdding(crypto.randomUUID())}
              >
                Add document
              </Btn>
            )}
          </>
        }
      >
        {documents.error && !documents.data ? (
          <LoadFailed
            title="Could not load the documents."
            bare
            error={documents.error}
            onRetry={documents.reload}
          />
        ) : !documents.data ? (
          <ListSkeleton />
        ) : documents.data.length === 0 ? (
          <EmptyState
            className="py-4"
            icon={<FileTextIcon />}
            title="No documents yet"
            hint="Add an identity card, a permit or a certificate, and the day it runs out."
          />
        ) : (
          <DocumentRows documents={documents.data} today={today} />
        )}
      </ErpSection>

      {can('employmentcontract:view') && (
        <ErpSection
          title="Contracts"
          description="Open a contract to keep its signed copy with it."
          count={contracts.data?.length}
          padded
          actions={
            can('employmentcontract:create') ? (
              <ButtonLink
                to={`${erpModulePath('hr', 'contracts')}?new=1&f.employee_id=${encodeURIComponent(employeeId)}`}
                icon={<PlusIcon className="size-3" />}
              >
                Add contract
              </ButtonLink>
            ) : undefined
          }
        >
          {contracts.error && !contracts.data ? (
            <LoadFailed
              title="Could not load the contracts."
              bare
              error={contracts.error}
              onRetry={contracts.reload}
            />
          ) : !contracts.data ? (
            <ListSkeleton />
          ) : contracts.data.length === 0 ? (
            <EmptyState
              className="py-4"
              icon={<ScrollTextIcon />}
              title="No contract yet"
              hint="Add the contract and the day it ends, if it has one."
            />
          ) : (
            <ul className="flex flex-col divide-y divide-edge">
              {contracts.data.map((contract) => (
                <ContractRow key={contract.id} contract={contract} today={today} />
              ))}
            </ul>
          )}
        </ErpSection>
      )}
      {adding && (
        <AddDocumentSheet
          key={adding}
          requestId={adding}
          employeeId={employeeId}
          onClose={() => setAdding(null)}
        />
      )}
    </ErpStack>
  );
}
