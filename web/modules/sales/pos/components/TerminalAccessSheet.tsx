import { useState } from 'react';
import { DownloadIcon, Share2Icon } from 'lucide-react';
import QRCode from 'qrcode';
import { Btn } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { QrSvg } from '@erp/components/QrSvg';
import { ERP_PATHS } from '@erp/erpPaths';

export function TerminalAccessSheet({ onClose }: { readonly onClose: () => void }) {
  const url = new URL(ERP_PATHS.posTerminal, window.location.origin).href;
  const [problem, setProblem] = useState('');
  const [saving, setSaving] = useState(false);

  async function download() {
    setProblem('');
    setSaving(true);
    try {
      const link = document.createElement('a');
      link.href = await QRCode.toDataURL(url, { width: 768, margin: 4 });
      link.download = 'pos-terminal.png';
      link.click();
    } catch {
      setProblem('Could not save the QR image. Copy the terminal link instead.');
    } finally {
      setSaving(false);
    }
  }

  async function share() {
    setProblem('');
    try {
      await navigator.share({ title: 'Open POS terminal', url });
    } catch (err) {
      if (!(err instanceof DOMException && err.name === 'AbortError')) {
        setProblem('Could not share the terminal link. Copy it instead.');
      }
    }
  }

  return (
    <ErpDialog
      open
      size="small"
      hue="emerald"
      title="Open POS on another device"
      onClose={onClose}
      footer={<ErpDialogCancel>Close</ErpDialogCancel>}
    >
      <div className="flex flex-col items-center gap-4 text-sm text-ink2">
        <p>
          Scan this reusable QR code with the device camera to open the till. A new device needs
          pairing. Cashiers sign in on the paired device.
        </p>
        <div className="rounded-[var(--radius)] bg-white p-6">
          <QrSvg value={url} size={192} label="POS terminal QR code" />
        </div>
        <div className="flex w-full items-center gap-2 rounded-[var(--radius)] border border-border-default bg-surface-75 p-3">
          <span className="min-w-0 flex-1 break-all font-mono text-xs">{url}</span>
          <CopyButton label="Copy terminal link" value={url} />
        </div>
        <div className="flex flex-wrap gap-2">
          <Btn
            variant="primary"
            loading={saving}
            onClick={() => void download()}
            icon={<DownloadIcon className="size-4" />}
          >
            Download QR
          </Btn>
          {typeof navigator.share === 'function' && (
            <Btn
              variant="quiet"
              onClick={() => void share()}
              icon={<Share2Icon className="size-4" />}
            >
              Share link
            </Btn>
          )}
        </div>
        {problem && <p role="alert">{problem}</p>}
      </div>
    </ErpDialog>
  );
}
