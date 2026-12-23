import { useRef, useState, type ReactNode } from 'react';
import { DownloadIcon, PrinterIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { printElement } from '@erp/components/printFrame';
import type { SharedDocument } from '@erp/platform/sharedDocumentApi';
import { CompanyPage } from './CompanyPage';
import { SharedDocumentPaper } from './SharedDocumentPaper';

export const said = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;

/** One document on a company's page, to read, print or download. */
export function DocumentView({
  doc,
  savePdf,
  problem,
  actions,
  note,
  children,
}: {
  readonly doc: SharedDocument;
  readonly savePdf: () => Promise<void>;
  readonly problem?: string | null;
  /** Before the PDF and print buttons. */
  readonly actions?: ReactNode;
  /** Above the paper. */
  readonly note?: ReactNode;
  readonly children?: ReactNode;
}) {
  const paper = useRef<HTMLElement>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const name = `${doc.title} ${doc.number}`;
  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      await savePdf();
    } catch (err) {
      setError(said(err, 'The PDF was not downloaded. Please try again.'));
    } finally {
      setSaving(false);
    }
  };
  return (
    <CompanyPage
      wide
      company={{ name: doc.seller.name }}
      title={name}
      actions={
        <>
          {actions}
          <Btn
            variant="ghost"
            loading={saving}
            icon={<DownloadIcon aria-hidden="true" className="size-4" />}
            onClick={() => void save()}
          >
            Download PDF
          </Btn>
          <Btn
            variant="ghost"
            icon={<PrinterIcon aria-hidden="true" className="size-4" />}
            onClick={() => {
              if (paper.current) printElement(paper.current, name);
            }}
          >
            Print
          </Btn>
        </>
      }
    >
      {(error || problem) && <ErpFormError>{error ?? problem}</ErpFormError>}
      {note}
      <SharedDocumentPaper ref={paper} document={doc} />
      {children}
    </CompanyPage>
  );
}
