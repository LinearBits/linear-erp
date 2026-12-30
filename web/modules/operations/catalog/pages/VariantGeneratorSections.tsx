import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Grid3x3Icon, ListIcon, PlusIcon, Wand2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Meter,
  TextInput,
} from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { rescueFocus } from '@erp/components/focusRescue';
import { SearchField } from '@erp/components/HubParts';
import { ErpSection, ViewToggle } from '@erp/components/PageKit';
import { ATTRIBUTE_TEMPLATES } from '../lib/attributeTemplates';
import {
  MAX_COMBINATIONS,
  parseValueList,
  previewVariantName,
  previewVariantSku,
  type Combination,
  type OptionSet,
} from '../lib/variantMatrix';
import { CombinationList, MatrixGrid } from '../components/VariantMatrix';

const COMBO_VIEWS = ['matrix', 'list'] as const;
const COMBO_VIEW_OPTIONS = [
  { value: 'matrix', label: 'Matrix', icon: Grid3x3Icon },
  { value: 'list', label: 'List with SKUs', icon: ListIcon },
] as const;

export interface Failure {
  readonly key: string;
  readonly name: string;
  readonly message: string;
}

const NEW_OPTION = 'new-option';

/** A name and comma-separated values typed (or taken from a template) for this run only. */
export function AddOptionSection({
  onAdd,
  onTyping,
}: {
  /** Whether the option was added; a refused one keeps what was typed. */
  readonly onAdd: (name: string, values: readonly string[]) => boolean;
  /** Whether a name or values are typed but not yet added, so leaving can ask first. */
  readonly onTyping: (key: string, typed: boolean) => void;
}) {
  const [name, setName] = useState('');
  const [values, setValues] = useState('');
  const typed = name.trim() !== '' || values.trim() !== '';
  useEffect(() => {
    onTyping(NEW_OPTION, typed);
  }, [typed, onTyping]);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!onAdd(name, parseValueList(values))) return;
    setName('');
    setValues('');
  };
  return (
    <ErpSection title="Add an option" padded>
      <form className="flex flex-col gap-2" onSubmit={submit}>
        <div className="grid gap-2 sm:grid-cols-[10rem_minmax(0,1fr)]">
          <Field label="Name" dense>
            <TextInput
              value={name}
              autoComplete="off"
              placeholder="Material"
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field label="Values" hint="Separate with commas." dense>
            <TextInput
              value={values}
              autoComplete="off"
              placeholder="Cotton, Linen"
              onChange={(e) => setValues(e.target.value)}
            />
          </Field>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Btn
            variant="ghost"
            size="sm"
            type="submit"
            disabled={!name.trim() || parseValueList(values).length === 0}
            icon={<PlusIcon className="size-3.5" />}
          >
            Add option
          </Btn>
          <label className="ms-auto flex items-center gap-1.5">
            <span className={cn(chromeText.xs, 'text-ink3')}>From a template</span>
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              value=""
              onChange={(e) => {
                const t = ATTRIBUTE_TEMPLATES.find((x) => x.id === e.target.value);
                if (t)
                  onAdd(
                    t.name,
                    t.values.map((v) => v.value),
                  );
              }}
            >
              <option value="">Choose…</option>
              {ATTRIBUTE_TEMPLATES.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
          </label>
        </div>
      </form>
    </ErpSection>
  );
}

/**
 * The combinations of the picked values, ticked to create: a matrix when two
 * options are in play (or a list with SKU previews, the viewer's choice), a
 * list otherwise; then the create button, its progress and what failed.
 */
export function CombinationsSection({
  total,
  combos,
  freshCount,
  toCreateCount,
  active,
  existing,
  excluded,
  onToggle,
  onSelectMatches,
  productName,
  skuBase,
  busy,
  progress,
  canCreate,
  onCreate,
  retryCount,
  onRetry,
  failures,
}: {
  /** Every combination of the picked values, possibly more than one run allows. */
  readonly total: number;
  readonly combos: readonly Combination[];
  readonly freshCount: number;
  readonly toCreateCount: number;
  /** The options with at least one value picked. */
  readonly active: readonly OptionSet[];
  readonly existing: ReadonlySet<string>;
  readonly excluded: ReadonlySet<string>;
  readonly onToggle: (key: string) => void;
  readonly onSelectMatches: (keys: readonly string[], selected: boolean) => void;
  readonly productName: string;
  readonly skuBase: { readonly sku: string; readonly name: string } | null;
  readonly busy: boolean;
  readonly progress: { readonly processed: number; readonly total: number };
  /** The product is loaded, the price is valid, and the viewer may create variants. */
  readonly canCreate: boolean;
  readonly onCreate: () => void;
  readonly retryCount: number;
  readonly onRetry: () => void;
  readonly failures: readonly Failure[];
}) {
  const [view, setView] = useViewMode(COMBO_VIEWS, 'matrix', 'combos');
  const [search, setSearch] = useState('');
  const failuresRef = useRef<HTMLUListElement>(null);
  useEffect(() => {
    if (failures.length > 0) rescueFocus(failuresRef);
  }, [failures]);
  const tooMany = total > MAX_COMBINATIONS;
  const [rows, cols] = active;
  const twoD = active.length === 2 && !tooMany;
  const term = search.trim().toLowerCase();
  const visible = term
    ? combos.filter((combo) =>
        [
          previewVariantName(productName, combo.attributes),
          skuBase ? previewVariantSku(skuBase, combo.attributes) : '',
        ].some((value) => value.toLowerCase().includes(term)),
      )
    : combos;
  const selectable = visible.filter((combo) => !existing.has(combo.key)).map((combo) => combo.key);
  const matrix = twoD && !term && view === 'matrix' && rows && cols ? { rows, cols } : null;
  return (
    <ErpSection
      id="combinations"
      title="Combinations"
      count={total > 0 ? total : undefined}
      description={
        total > 0 && !tooMany
          ? `${formatCount(freshCount)} new · ${countOf(total - freshCount, 'already exists', 'already exist')}`
          : undefined
      }
      actions={
        twoD && !term ? (
          <ViewToggle
            label="Show combinations as"
            options={COMBO_VIEW_OPTIONS}
            value={view}
            onChange={setView}
          />
        ) : undefined
      }
      landmark
      className="min-w-0"
      resetKeys={[view, total]}
    >
      {combos.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 px-3 py-2">
          <SearchField
            label="Search combinations"
            placeholder="Name or SKU"
            value={search}
            onChange={setSearch}
            onClear={() => setSearch('')}
            className="w-48 max-w-full"
          />
          <Btn
            variant="quiet"
            disabled={!selectable.some((key) => excluded.has(key))}
            onClick={() => onSelectMatches(selectable, true)}
          >
            Select visible
          </Btn>
          <Btn
            variant="quiet"
            disabled={!selectable.some((key) => !excluded.has(key))}
            onClick={() => onSelectMatches(selectable, false)}
          >
            Deselect visible
          </Btn>
        </div>
      )}
      {tooMany ? (
        <EmptyState
          title={`${formatCount(total)} combinations is too many at once`}
          hint={`Pick fewer values; one run creates at most ${formatCount(MAX_COMBINATIONS)}.`}
        />
      ) : combos.length === 0 ? (
        <EmptyState
          icon={<Wand2Icon />}
          title="Pick some values"
          hint="Each value you pick under an option multiplies the variants: 3 sizes × 2 colors make 6."
        />
      ) : visible.length === 0 ? (
        <EmptyState title="No matching combinations" hint="Try a different name or SKU." />
      ) : matrix ? (
        <div className="p-2">
          <MatrixGrid
            rows={matrix.rows}
            cols={matrix.cols}
            combos={combos}
            existing={existing}
            excluded={excluded}
            onToggle={onToggle}
          />
        </div>
      ) : (
        <CombinationList
          combos={visible}
          existing={existing}
          excluded={excluded}
          onToggle={onToggle}
          productName={productName}
          skuBase={skuBase}
        />
      )}
      {combos.length > 0 && (
        <div className="flex flex-col gap-2 border-t border-edge px-3 py-2.5">
          {busy && (
            <Meter
              value={progress.processed}
              max={progress.total}
              tone="accent"
              height={4}
              label={`Processed ${formatCount(progress.processed)} of ${formatCount(progress.total)}`}
            />
          )}
          <div className="flex flex-wrap items-center gap-2">
            <span role="status" className={cn(chromeText.xs, 'flex-1 text-ink3')}>
              {busy
                ? `Processed ${formatCount(progress.processed)} of ${formatCount(progress.total)}…`
                : 'Names and SKUs are given by the server; a taken SKU gets -2, -3…'}
            </span>
            {retryCount > 0 && retryCount < toCreateCount && (
              <Btn variant="quiet" disabled={!canCreate || busy} onClick={onRetry}>
                {`Retry ${countOf(retryCount, 'failed variant')}`}
              </Btn>
            )}
            <Btn
              variant="primary"
              loading={busy}
              disabled={toCreateCount === 0 || !canCreate || busy}
              icon={<Wand2Icon className="size-3.5" />}
              onClick={onCreate}
            >
              {retryCount > 0 && retryCount === toCreateCount
                ? `Retry ${countOf(retryCount, 'failed variant')}`
                : `Create ${countOf(toCreateCount, 'variant')}`}
            </Btn>
          </div>
        </div>
      )}
      {failures.length > 0 && (
        <ul
          ref={failuresRef}
          tabIndex={-1}
          className="border-t border-edge px-3 py-2 outline-none"
          aria-label="Not created"
        >
          {failures.map((f) => (
            <li key={f.key} className={cn(chromeText.xs, 'py-0.5 text-bad')}>
              {`${f.name}: ${f.message}`}
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
