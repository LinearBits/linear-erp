import { useEffect, useRef, useState } from 'react';
import { CrosshairIcon, Loader2Icon } from 'lucide-react';
import type { SheetConfig, SheetPreset } from '../../lib/types';
import { downloadBlob, timestampSuffix } from '../../lib/download';
import { useProjectStore } from '../../store/projectStore';
import { alignmentFileName } from '../export/exportDialogModel';
import type { JSX } from 'react';

type TestPageStatus = 'idle' | 'working' | 'done' | 'error';

export interface AlignmentTestButtonProps {
  sheet: SheetConfig;
  labelWidthMm: number;
  labelHeightMm: number;
  preset: SheetPreset | null;
  label?: string | undefined;
  className?: string | undefined;
  statusClassName?: string | undefined;
  doneText?: string | undefined;
  /** Set by the command palette; the button downloads once and clears it. */
  requested?: boolean | undefined;
  onRequestHandled?: (() => void) | undefined;
}

export function AlignmentTestButton({
  sheet,
  labelWidthMm,
  labelHeightMm,
  preset,
  label = 'Alignment test page',
  className = 'button button--small',
  statusClassName,
  doneText = 'Test page downloaded',
  requested = false,
  onRequestHandled,
}: AlignmentTestButtonProps): JSX.Element {
  const projectName = useProjectStore((state) => state.meta.name);
  const [status, setStatus] = useState<TestPageStatus>('idle');
  const mounted = useRef(false);
  const armed = useRef(false);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  useEffect(() => {
    setStatus((current) => (current === 'working' ? current : 'idle'));
  }, [sheet, labelWidthMm, labelHeightMm, preset]);

  const download = async () => {
    setStatus('working');
    try {
      const { exportAlignmentPdf } = await import('../../lib/pdfExport');
      const blob = await exportAlignmentPdf(sheet, labelWidthMm, labelHeightMm, preset);
      downloadBlob(blob, alignmentFileName(projectName, timestampSuffix()));
      if (mounted.current) setStatus('done');
    } catch {
      if (mounted.current) setStatus('error');
    }
  };
  const downloadRef = useRef(download);
  downloadRef.current = download;

  useEffect(() => {
    if (!requested) {
      armed.current = false;
      return;
    }
    if (armed.current) return;
    armed.current = true;
    onRequestHandled?.();
    void downloadRef.current();
  }, [requested, onRequestHandled]);

  const working = status === 'working';
  return (
    <>
      <button
        tabIndex={working ? -1 : 0}
        type="button"
        className={className}
        disabled={working}
        aria-busy={working}
        title="A one-page PDF of every label outline and number at the current nudge. Print it at 100% and hold it against a label sheet."
        onClick={() => void download()}
      >
        {working ? (
          <Loader2Icon size={13} className="sheet-spin" aria-hidden="true" />
        ) : (
          <CrosshairIcon size={13} aria-hidden="true" />
        )}
        {label}
      </button>
      <span
        role="status"
        className={statusClassName}
        data-status={status}
        hidden={status === 'idle' || status === 'working'}
      >
        {status === 'done'
          ? doneText
          : status === 'error'
            ? 'The test page couldn’t be created. Try again.'
            : ''}
      </span>
    </>
  );
}
