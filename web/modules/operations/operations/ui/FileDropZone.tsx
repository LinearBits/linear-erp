import { useId, useState, type ChangeEvent, type DragEvent } from 'react';
import { DownloadIcon, UploadIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';

/**
 * A drop target that is also a file picker for one .csv file, with the
 * template beside it. A problem with the file is tied to the picker.
 */
export function FileDropZone({
  hint,
  error,
  onFile,
  onTemplate,
}: {
  readonly hint: string;
  readonly error: string | null;
  readonly onFile: (file: File | undefined) => void;
  readonly onTemplate: () => void;
}) {
  const [dragging, setDragging] = useState(false);
  const errorId = useId();
  return (
    <ErpStack tight>
      {error && <ErpFormError id={errorId}>{error}</ErpFormError>}
      <label
        onDragOver={(e: DragEvent<HTMLLabelElement>) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e: DragEvent<HTMLLabelElement>) => {
          e.preventDefault();
          setDragging(false);
          onFile(e.dataTransfer.files[0]);
        }}
        className={cn(
          'flex cursor-pointer flex-col items-center gap-2 rounded-[var(--radius)] border-2 border-dashed px-4 py-8 text-center transition-colors motion-reduce:transition-none focus-within:border-[var(--eh,var(--accent))]',
          dragging
            ? 'border-[var(--eh,var(--accent))] bg-[var(--eh-soft,var(--panel2))]'
            : 'border-edge bg-panel2',
        )}
      >
        <UploadIcon aria-hidden="true" className="size-6 text-[var(--eh,var(--accent))]" />
        <span className={cn(chromeText.sm, 'font-medium text-ink')}>
          Drop a .csv file here, or choose one
        </span>
        <span className={cn(chromeText.xs, 'text-ink3')}>{hint}</span>
        <input
          type="file"
          accept=".csv,text/csv"
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? errorId : undefined}
          className="sr-only"
          onChange={(e: ChangeEvent<HTMLInputElement>) => {
            onFile(e.target.files?.[0]);
            e.target.value = '';
          }}
        />
      </label>
      <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
        Not sure of the columns?
        <Btn
          size="xs"
          variant="ghost"
          icon={<DownloadIcon className="size-3" />}
          onClick={onTemplate}
        >
          Download the template
        </Btn>
      </p>
    </ErpStack>
  );
}
