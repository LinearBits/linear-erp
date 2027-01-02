import { useMemo, useState, type ChangeEvent } from 'react';
import { UploadIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { Segments } from '@erp/components/Segments';
import { countOf } from '@erp/kit/format';
import type { DecisionTableDoc } from './model';
import { parseTableCsv, tableToCsv } from './tableInsights';

/** Compact CSV import modal with live preview and append/replace mode. */
export function TableCsvSheet({
  open,
  doc,
  onImport,
  onClose,
}: {
  readonly open: boolean;
  readonly doc: DecisionTableDoc;
  readonly onImport: (next: DecisionTableDoc, count: number) => void;
  readonly onClose: () => void;
}) {
  const [raw, setRaw] = useState('');
  const [mode, setMode] = useState<'append' | 'replace'>('append');
  const parsed = useMemo(() => (raw.trim() ? parseTableCsv(raw, doc) : null), [doc, raw]);

  const onFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    setRaw(await file.text());
    event.target.value = '';
  };

  const apply = () => {
    if (!parsed || parsed.error || parsed.rows.length === 0) return;
    const rules = mode === 'replace' ? [...parsed.rows] : [...doc.rules, ...parsed.rows];
    onImport({ ...doc, rules }, parsed.rows.length);
    setRaw('');
    onClose();
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      title="Import CSV rows"
      subtitle={`Columns: ${[...doc.inputs, ...doc.outputs, 'note'].join(', ')}`}
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <ErpDialogCancel />
          <Btn
            size="sm"
            variant="primary"
            disabled={!parsed || Boolean(parsed.error) || parsed.rows.length === 0}
            onClick={apply}
          >
            {parsed && parsed.rows.length > 0
              ? `${mode === 'replace' ? 'Replace with' : 'Add'} ${countOf(parsed.rows.length, 'row')}`
              : 'Import rows'}
          </Btn>
        </div>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Segments<'append' | 'replace'>
            label="Import mode"
            value={mode}
            onChange={setMode}
            options={[
              { value: 'append', label: 'Append rows' },
              { value: 'replace', label: 'Replace all' },
            ]}
          />
          <div className="flex items-center gap-2">
            <Btn size="xs" variant="quiet" onClick={() => setRaw(tableToCsv(doc))}>
              Load current rows
            </Btn>
            <label className="cursor-pointer">
              <input
                type="file"
                accept=".csv,text/csv"
                className="sr-only"
                onChange={(e) => void onFile(e)}
              />
              <span
                className={cn(
                  chromeText.xs,
                  'inline-flex h-[26px] items-center gap-1 rounded-[calc(var(--radius)-2px)] border border-edge bg-panel px-2 font-medium text-ink2 hover:bg-panel2 hover:text-ink',
                )}
              >
                <UploadIcon className="size-3" aria-hidden="true" />
                Upload .csv
              </span>
            </label>
          </div>
        </div>
        <Field
          label="Paste CSV"
          hint="Use *, >= 100, != foo, contains bar, or in a,b inside condition cells."
          error={parsed?.error ?? null}
        >
          <TextArea
            rows={7}
            className="font-mono text-xs"
            placeholder={[...doc.inputs, ...doc.outputs, 'note'].join(',')}
            value={raw}
            onChange={(event) => setRaw(event.target.value)}
          />
        </Field>
        {parsed && !parsed.error && parsed.rows.length > 0 && (
          <p className={cn(chromeText.xs, 'm-0 text-good')}>
            Ready to import {countOf(parsed.rows.length, 'row')}. You can undo immediately
            afterward.
          </p>
        )}
      </div>
    </ErpDialog>
  );
}
