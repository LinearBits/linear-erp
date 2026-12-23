import { useState } from 'react';
import { FileTextIcon, PlusIcon } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { useErpCan } from '@erp/hooks/useErpSession';
import { AddDocumentSheet } from '../documents/AddDocumentSheet';
import { DocumentRows } from '../documents/DocumentRows';
import { useStaffDocuments } from '../documents/useStaffDocuments';
import { ListSkeleton } from '../hub/PersonLine';

/** The caller's own identity papers and permits, and adding a new one for HR to check. */
export function MyDocumentsPanel({ employeeId }: { readonly employeeId: string }) {
  const can = useErpCan();
  const [adding, setAdding] = useState<string | null>(null);
  const documents = useStaffDocuments(employeeId);
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      id="my-documents"
      title="My documents"
      description="Your identity papers and permits. Only you and the people who check them can open them."
      actions={
        can('employeedocument:create') ? (
          <Btn
            size="xs"
            variant="primary"
            icon={<PlusIcon className="size-3" />}
            onClick={() => setAdding(crypto.randomUUID())}
          >
            Add document
          </Btn>
        ) : undefined
      }
    >
      {documents.error && !documents.data ? (
        <LoadFailed
          title="Could not load your documents."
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
          hint="Add your identity card or permit here instead of sending it by email."
        />
      ) : (
        <DocumentRows documents={documents.data} today={localIsoDay()} />
      )}
      {adding && (
        <AddDocumentSheet
          key={adding}
          requestId={adding}
          employeeId={employeeId}
          own
          onClose={() => setAdding(null)}
        />
      )}
    </ErpSection>
  );
}
