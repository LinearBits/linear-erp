import { DownloadIcon, FileSpreadsheetIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf, formatList } from '@erp/kit/format';
import { ErpGrid } from '@erp/components/PageKit';
import { downloadImportTemplate } from '../lib/download';
import type { ImportTarget } from '../lib/importCatalog';

/** One card per record type the viewer may import, each with its template. */
export function ImportTargetPicker({
  targets,
  onChoose,
}: {
  readonly targets: readonly ImportTarget[];
  readonly onChoose: (target: ImportTarget) => void;
}) {
  return (
    <ErpGrid as="ul" min="15rem" label="What to import">
      {targets.map((t) => {
        const required = t.fields.filter((f) => f.required).map((f) => f.label);
        return (
          <li
            key={t.id}
            className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] transition-colors hover:border-[var(--eh-line)] motion-reduce:transition-none"
          >
            <button
              tabIndex={0}
              type="button"
              onClick={() => onChoose(t)}
              className={cn(focusRing, 'flex min-w-0 flex-1 items-start gap-2 rounded text-start')}
            >
              <span
                aria-hidden="true"
                className="grid size-8 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] text-[var(--eh-ink,var(--accent))]"
              >
                <FileSpreadsheetIcon className="size-4" />
              </span>
              <span className="min-w-0">
                <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>{t.label}</span>
                <span className={cn(chromeText.xs, 'block text-ink3')}>{t.description}</span>
                <span className={cn(chromeText.xs, 'mt-1 block text-ink3')}>
                  {required.length > 0
                    ? `${countOf(t.fields.length, 'column')} · ${formatList(required)} required`
                    : countOf(t.fields.length, 'column')}
                </span>
              </span>
            </button>
            <Btn
              size="xs"
              variant="quiet"
              className="self-start"
              icon={<DownloadIcon className="size-3" />}
              aria-label={`Download the ${t.label.toLowerCase()} template`}
              onClick={() => downloadImportTemplate(t)}
            >
              Template
            </Btn>
          </li>
        );
      })}
    </ErpGrid>
  );
}
