import { useMemo } from 'react';
import { ArrowLeftRightIcon } from 'lucide-react';
import { Btn, Field } from '@linearbits/sdk/ui';
import { hueForCategory, PLATFORM_CATEGORIES } from '@linearbits/sdk';
import { ErpSection } from '@erp/components/PageKit';
import { measureToken, type PivotMeasure } from '../lib/pivot';
import type { PivotDimension, PivotEntity } from '../lib/pivotCatalog';
import type { ParamPatch } from '../lib/params';
import { SELECT_CLS } from './ReportParts';

/** What the pivot groups: the record type, its row and column fields, and the measure. */
export function PivotSettings({
  available,
  entity,
  rowDim,
  colDim,
  measure,
  update,
}: {
  readonly available: readonly PivotEntity[];
  readonly entity: PivotEntity;
  readonly rowDim: PivotDimension;
  readonly colDim: PivotDimension | null;
  readonly measure: PivotMeasure;
  readonly update: (patch: ParamPatch) => void;
}) {
  const grouped = useMemo(
    () =>
      PLATFORM_CATEGORIES.map((category) => ({
        category,
        entities: available.filter((e) => e.group === category),
      })).filter((g) => g.entities.length > 0),
    [available],
  );
  return (
    <ErpSection title="Pivot settings" hue={hueForCategory(entity.group)} landmark padded>
      <div className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2 lg:grid-cols-[1.2fr_1fr_auto_1fr_1.2fr] lg:items-end">
        <Field label="Report on" dense>
          <select
            className={SELECT_CLS}
            value={entity.id}
            onChange={(e) =>
              update({ entity: e.target.value, rows: null, cols: null, measure: null })
            }
          >
            {grouped.map((g) => (
              <optgroup key={g.category} label={g.category}>
                {g.entities.map((e) => (
                  <option key={e.id} value={e.id}>
                    {e.label}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
        </Field>
        <Field label="Rows" dense>
          <select
            className={SELECT_CLS}
            value={rowDim.id}
            onChange={(e) =>
              update({
                rows: e.target.value,
                cols: colDim?.id === e.target.value ? null : (colDim?.id ?? null),
              })
            }
          >
            {entity.dimensions.map((d) => (
              <option key={d.id} value={d.id}>
                {d.label}
              </option>
            ))}
          </select>
        </Field>
        <Btn
          variant="ghost"
          icon={<ArrowLeftRightIcon className="size-3.5" />}
          disabled={!colDim}
          onClick={() => colDim && update({ rows: colDim.id, cols: rowDim.id })}
          aria-label="Swap rows and columns"
          title="Swap rows and columns"
        >
          <span className="lg:sr-only">Swap</span>
        </Btn>
        <Field label="Columns" dense>
          <select
            className={SELECT_CLS}
            value={colDim?.id ?? ''}
            onChange={(e) => update({ cols: e.target.value || null })}
          >
            <option value="">None</option>
            {entity.dimensions
              .filter((d) => d.id !== rowDim.id)
              .map((d) => (
                <option key={d.id} value={d.id}>
                  {d.label}
                </option>
              ))}
          </select>
        </Field>
        <Field label="Measure" dense>
          <select
            className={SELECT_CLS}
            value={measureToken(measure)}
            onChange={(e) =>
              update({ measure: e.target.value === 'count' ? null : e.target.value })
            }
          >
            <option value="count">Number of {entity.label.toLowerCase()}</option>
            {entity.measures.map((m) => (
              <option key={`sum:${m.field}`} value={`sum:${m.field}`}>
                Total {m.label.toLowerCase()}
              </option>
            ))}
            {entity.measures.map((m) => (
              <option key={`avg:${m.field}`} value={`avg:${m.field}`}>
                Average {m.label.toLowerCase()}
              </option>
            ))}
          </select>
        </Field>
      </div>
    </ErpSection>
  );
}
