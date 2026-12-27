import { TemplateGallery } from '@linearbits/shared/templates/ui';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { Sheet } from '@erp/components/Sheet';
import { rowsInWords } from './tableInWords';
import type { TableStarter, useTableStarters } from './useTableStarters';

const SHOWN_ROWS = 2;

function StarterWords({ starter }: { readonly starter: TableStarter }) {
  const rows = rowsInWords(starter.payload.doc);
  return (
    <ul className={cn(chromeText.xs, 'm-0 flex list-none flex-col gap-1 p-0 text-ink3')}>
      {rows.slice(0, SHOWN_ROWS).map((row) => (
        <li key={row} className="line-clamp-2">
          {row}
        </li>
      ))}
      {rows.length > SHOWN_ROWS && (
        <li>{`and ${countOf(rows.length - SHOWN_ROWS, 'more row')}`}</li>
      )}
    </ul>
  );
}

/** Every ready decision table with its first rows in plain words, and the person's own. */
export function TableStarterSheet({
  open,
  starters,
  onClose,
  onPick,
  onEdit,
}: {
  readonly open: boolean;
  readonly starters: ReturnType<typeof useTableStarters>;
  readonly onClose: () => void;
  readonly onPick: (starter: TableStarter) => void;
  readonly onEdit?: ((starter: TableStarter) => void) | undefined;
}) {
  return (
    <Sheet
      open={open}
      onClose={onClose}
      title="Ready decision tables"
      subtitle="Pick one to put it in the grid, then change any cell."
    >
      <TemplateGallery
        {...starters.gallery}
        onPick={onPick}
        onEdit={onEdit}
        renderPreview={(starter) => <StarterWords starter={starter} />}
        renderMeta={(starter) => countOf(starter.payload.doc.rules.length, 'row')}
        searchLabel="Search ready tables"
        searchPlaceholder="Discount, delivery, leave"
      />
    </Sheet>
  );
}
