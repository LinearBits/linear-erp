import { useMemo, useState, type ChangeEvent } from 'react';
import { UploadIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { countOf } from '@erp/kit/format';
import { parsePortableWorkflows, type PortableWorkflow } from '../lib/workflowPortable';

/** Imports one or more workflows from pasted JSON or a `.json` file as drafts (off by default). */
export function WorkflowImportSheet({
  open,
  busy,
  onImport,
  onClose,
}: {
  readonly open: boolean;
  readonly busy: boolean;
  readonly onImport: (items: readonly PortableWorkflow[]) => Promise<void>;
  readonly onClose: () => void;
}) {
  const [raw, setRaw] = useState('');
  const parsed = useMemo(() => (raw.trim() ? parsePortableWorkflows(raw) : null), [raw]);

  const onFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    setRaw(await file.text());
    event.target.value = '';
  };

  const submit = async () => {
    if (!parsed || parsed.error || parsed.items.length === 0) return;
    await onImport(parsed.items);
    setRaw('');
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      title="Import workflow JSON"
      subtitle="Imported workflows start off as drafts so you can review them safely."
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <ErpDialogCancel />
          <Btn
            size="sm"
            variant="primary"
            loading={busy}
            disabled={!parsed || Boolean(parsed.error) || parsed.items.length === 0}
            onClick={() => void submit()}
          >
            {parsed && parsed.items.length > 0
              ? `Import ${countOf(parsed.items.length, 'workflow')}`
              : 'Import'}
          </Btn>
        </div>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex justify-end">
          <label className="cursor-pointer">
            <input
              type="file"
              accept=".json,application/json"
              className="sr-only"
              onChange={(event) => void onFile(event)}
            />
            <span
              className={cn(
                chromeText.xs,
                'inline-flex h-[26px] items-center gap-1 rounded-[calc(var(--radius)-2px)] border border-edge bg-panel px-2 font-medium text-ink2 hover:bg-panel2 hover:text-ink',
              )}
            >
              <UploadIcon className="size-3" aria-hidden="true" />
              Upload .json
            </span>
          </label>
        </div>
        <Field label="Workflow JSON" error={parsed?.error ?? null}>
          <TextArea
            rows={8}
            className="font-mono text-xs"
            placeholder='{"version":1,"name":"My workflow","nodes":[],"edges":[]}'
            value={raw}
            onChange={(event) => setRaw(event.target.value)}
          />
        </Field>
        {parsed && !parsed.error && (
          <ul className="m-0 list-none space-y-1 p-0">
            {parsed.items.map((item, idx) => (
              <li
                key={`${item.name}:${idx}`}
                className={cn(
                  chromeText.xs,
                  'rounded border border-good/35 bg-goodbg/30 px-2.5 py-1 text-ink',
                )}
              >
                <span className="font-medium">{item.name}</span> ·{' '}
                {countOf(item.nodes.length, 'step')}
              </li>
            ))}
          </ul>
        )}
      </div>
    </ErpDialog>
  );
}
