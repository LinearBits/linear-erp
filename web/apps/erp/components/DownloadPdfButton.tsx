import { useState } from 'react';
import { DownloadIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { downloadDocumentPdf, type DocumentPdf } from '@erp-platform/api/documentPdf';
import { errorText } from './useEntityTableParams';

/** Saves a document as the PDF its customer or supplier gets. */
export function DownloadPdfButton({
  document,
  id,
  size,
  label = 'Download PDF',
}: DocumentPdf & {
  readonly size?: 'sm' | undefined;
  readonly label?: string | undefined;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const download = async () => {
    setBusy(true);
    try {
      await downloadDocumentPdf({ document, id });
    } catch (error) {
      toast.push(errorText(error, 'The PDF was not downloaded.'), 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <Btn
      variant="ghost"
      {...(size ? { size } : {})}
      loading={busy}
      icon={<DownloadIcon className="size-3.5" />}
      onClick={() => void download()}
    >
      {label}
    </Btn>
  );
}
