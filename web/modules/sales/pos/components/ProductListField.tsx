import { XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { RefPicker } from '@erp/components/RefPicker';

/** Products picked one at a time, each with a way to take it off again. */
export function ProductListField({
  label,
  hint,
  name,
  value,
  disabled,
  empty,
  onChange,
}: {
  readonly label: string;
  readonly hint: string;
  readonly name: string;
  readonly value: readonly string[];
  readonly disabled: boolean;
  /** Said while nothing is picked. */
  readonly empty: string;
  readonly onChange: (next: readonly string[]) => void;
}) {
  const names = useErpResource(
    value.length > 0 ? `entity:Product:named:${value.join(',')}` : null,
    (signal) => fetchEntitiesById('Product', value, signal, ['id', 'name']),
    { keepPrevious: `pos:products-named:${name}` },
  );
  const nameOf = (id: string) => {
    const row = names.data?.find((product) => product.id === id);
    if (row) return pickRecordLabel(row);
    if (names.error) return 'Name not loaded';
    return names.data && !names.loading ? 'No longer in the catalog' : 'Loading…';
  };
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {!disabled && (
        <Field label={label} hint={hint}>
          <RefPicker
            entity="Product"
            label={label}
            name={name}
            value=""
            allowCreate={false}
            placeholder="Find a product"
            filter={{ is_active: true }}
            onChange={(id) => {
              if (id && !value.includes(id)) onChange([...value, id]);
            }}
          />
        </Field>
      )}
      {value.length === 0 ? (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>{empty}</p>
      ) : (
        <ul aria-label={label} className="m-0 flex list-none flex-wrap gap-1.5 p-0">
          {value.map((id) => (
            <li
              key={id}
              className={cn(
                chromeText.sm,
                'flex min-h-8 items-center gap-1 rounded-md border border-edge bg-panel2/50 ps-2.5 text-ink pointer-coarse:min-h-11',
                disabled && 'pe-2.5',
              )}
            >
              <span dir="auto" className="min-w-0 break-words">
                {nameOf(id)}
              </span>
              {!disabled && (
                <Btn
                  size="xs"
                  variant="quiet"
                  aria-label={`Take off ${nameOf(id)}`}
                  icon={<XIcon aria-hidden="true" className="size-3.5" />}
                  onClick={() => onChange(value.filter((other) => other !== id))}
                />
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
