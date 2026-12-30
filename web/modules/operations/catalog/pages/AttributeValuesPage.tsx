import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  ListChecksIcon,
  PlusIcon,
  ShapesIcon,
  XIcon,
} from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatList } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { RefreshButton } from '@erp/components/RefreshButton';
import { isPlainClick } from '../components/links';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import {
  attributeValueRows,
  attributeValuesPayload,
  parseValueList,
  type AttributeValue,
} from '../lib/variantMatrix';

const FIELDS = ['id', 'attribute_name', 'attribute_code', 'is_active', 'values', 'updated_at'];

/** Values typed to add: the new ones, and those the list already has (any case). */
export function valuesToAdd(
  current: readonly AttributeValue[],
  typed: string,
): { readonly added: AttributeValue[]; readonly repeated: string[] } {
  const known = new Set(current.map((v) => v.value.toLowerCase()));
  const added: AttributeValue[] = [];
  const repeated: string[] = [];
  for (const value of parseValueList(typed)) {
    if (known.has(value.toLowerCase())) repeated.push(value);
    else added.push({ value });
  }
  return { added, repeated };
}

function AttributeValuesCard({
  attribute,
  canEdit,
  hidden,
  onDirty,
}: {
  readonly attribute: ErpRecord;
  readonly canEdit: boolean;
  readonly hidden: boolean;
  readonly onDirty: (id: string, dirty: boolean) => void;
}) {
  const toast = useToast();
  const id = String(attribute.id);
  const name = str(attribute['attribute_name']) || 'Attribute';
  const [held, setHeld] = useState<{
    over: string;
    values: readonly AttributeValue[];
    version: string;
  } | null>(null);
  const [draft, setDraft] = useState<{
    original: readonly AttributeValue[];
    values: readonly AttributeValue[];
    version: string;
  } | null>(null);
  const [previous, setPrevious] = useState<readonly AttributeValue[] | null>(null);
  const [arrange, setArrange] = useState(false);
  const storedVersion = str(attribute['updated_at']);
  const visibleSave = held?.over === storedVersion ? held : null;
  const saved = useMemo(
    () => visibleSave?.values ?? attributeValueRows(attribute),
    [visibleSave, attribute],
  );
  const version = visibleSave?.version ?? storedVersion;
  const values = draft?.values ?? saved;
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dirty = draft !== null || typed.trim() !== '';
  const changed = Boolean(draft && draft.version !== version);
  useEffect(() => {
    onDirty(id, dirty);
    return () => onDirty(id, false);
  }, [dirty, id, onDirty]);

  const change = (next: readonly AttributeValue[]) => {
    const original = draft?.original ?? saved;
    setPrevious(values);
    setDraft(
      JSON.stringify(next) === JSON.stringify(original)
        ? null
        : {
            original,
            values: next,
            version: draft?.version ?? version,
          },
    );
    setError(null);
  };
  const move = (index: number, delta: number) => {
    const next = [...values];
    const [item] = next.splice(index, 1);
    if (!item) return;
    next.splice(index + delta, 0, item);
    change(next);
  };

  const add = () => {
    const { added, repeated } = valuesToAdd(values, typed);
    if (added.length) change([...values, ...added]);
    setTyped('');
    setError(repeated.length ? `Already listed: ${formatList(repeated)}.` : null);
  };

  const save = async () => {
    if (!draft || changed || busy || !canEdit || typed.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const result = await updateEntity(
        'ProductAttribute',
        id,
        { values: attributeValuesPayload(values) },
        draft.version || undefined,
      );
      setHeld({ over: storedVersion, values, version: str(result?.['updated_at']) || version });
      setDraft(null);
      setPrevious(null);
      toast.push(`Saved the ${name} values.`, 'success');
      invalidateErpResources('entity:ProductAttribute:');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The values were not saved.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <li
      hidden={hidden}
      className={cn(
        'erp-card min-w-0 flex-col gap-2 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]',
        hidden ? 'hidden' : 'flex',
      )}
    >
      <div>
        <p className={cn(chromeText.sm, 'font-semibold text-ink')}>{name}</p>
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {[
            str(attribute['attribute_code']),
            countOf(values.length, 'value'),
            attribute['is_active'] === false ? 'inactive' : '',
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
      </div>
      <ul className="m-0 flex list-none flex-wrap gap-1 p-0" aria-label={`${name} values`}>
        {values.map((v, index) => (
          <li
            key={v.value}
            className={cn(
              chromeText.tight,
              'inline-flex items-center gap-1 rounded-full border border-edge bg-panel2 py-0.5 ps-1.5 pe-0.5 text-ink2',
            )}
          >
            {v.color && (
              <span
                aria-hidden="true"
                className="size-2.5 rounded-full border border-edge2"
                style={{ backgroundColor: v.color }}
              />
            )}
            {v.value}
            {canEdit && arrange && (
              <>
                <input
                  type="color"
                  aria-label={`Swatch for ${v.value}`}
                  value={v.color && /^#[0-9a-f]{6}$/i.test(v.color) ? v.color : '#000000'}
                  className="size-6 cursor-pointer rounded border border-edge"
                  disabled={busy}
                  onChange={(event) =>
                    change(
                      values.map((row) =>
                        row === v ? { ...row, color: event.target.value } : row,
                      ),
                    )
                  }
                />
                <Btn
                  size="xs"
                  variant="quiet"
                  aria-label={`Move ${v.value} earlier`}
                  disabled={busy || index === 0}
                  icon={<ArrowLeftIcon className="size-3" />}
                  onClick={() => move(index, -1)}
                />
                <Btn
                  size="xs"
                  variant="quiet"
                  aria-label={`Move ${v.value} later`}
                  disabled={busy || index === values.length - 1}
                  icon={<ArrowRightIcon className="size-3" />}
                  onClick={() => move(index, 1)}
                />
              </>
            )}
            {canEdit && (
              <Btn
                variant="quiet"
                size="xs"
                aria-label={`Remove ${v.value}`}
                disabled={busy}
                icon={<XIcon className="size-3" />}
                onClick={() => change(values.filter((other) => other !== v))}
              />
            )}
          </li>
        ))}
      </ul>
      {values.length === 0 && <p className={cn(chromeText.xs, 'text-ink3')}>No values yet.</p>}
      {canEdit && (
        <>
          <div className="flex flex-wrap gap-1">
            {values.length > 0 && (
              <Btn
                size="xs"
                variant="quiet"
                disabled={busy}
                aria-expanded={arrange}
                onClick={() => setArrange(!arrange)}
              >
                {arrange ? 'Done' : 'Reorder and set colors'}
              </Btn>
            )}
            {previous && (
              <Btn
                size="xs"
                variant="quiet"
                disabled={busy}
                onClick={() => {
                  change(previous);
                  setPrevious(null);
                }}
              >
                Undo change
              </Btn>
            )}
          </div>
          <form
            className="flex gap-1.5"
            onSubmit={(e) => {
              e.preventDefault();
              add();
            }}
          >
            <label className="min-w-0 flex-1">
              <span className="sr-only">{`New ${name} values`}</span>
              <textarea
                rows={2}
                className={cn(INPUT_CLS, 'py-1')}
                placeholder="New values, separated by commas or lines"
                value={typed}
                disabled={busy}
                onChange={(e) => setTyped(e.target.value)}
              />
            </label>
            <Btn
              variant="ghost"
              size="xs"
              type="submit"
              disabled={busy || typed.trim() === ''}
              icon={<PlusIcon className="size-3.5" />}
            >
              Add
            </Btn>
          </form>
          {changed && (
            <ErpFormError>
              This attribute changed. Discard your edits to load the latest values.
            </ErpFormError>
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          {dirty && (
            <div className="flex justify-end gap-1.5">
              <Btn
                variant="quiet"
                size="xs"
                disabled={busy}
                onClick={() => {
                  setDraft(null);
                  setTyped('');
                  setPrevious(null);
                  setError(null);
                }}
              >
                Discard
              </Btn>
              <Btn
                variant="primary"
                size="xs"
                loading={busy}
                disabled={changed || !draft || Boolean(typed.trim())}
                onClick={() => void save()}
              >
                {busy
                  ? 'Saving…'
                  : typed.trim()
                    ? 'Add values before saving'
                    : `Save ${name} values`}
              </Btn>
            </div>
          )}
        </>
      )}
    </li>
  );
}

/**
 * `/erp/catalog/attribute-values`: every attribute's list of values (sizes,
 * colours…), added to or trimmed and saved per attribute. The values build
 * variants in the generator.
 */
export default function AttributeValuesPage() {
  const can = useErpCan();
  const canEdit = can('productattribute:edit');
  const canCreate = can('productattribute:create');
  const navigate = useNavigate();
  const [query, setQuery] = useQueryText('q');
  const [edited, setEdited] = useState<ReadonlySet<string>>(new Set());
  const onDirty = useCallback((id: string, dirty: boolean) => {
    setEdited((prev) => {
      if (prev.has(id) === dirty) return prev;
      const next = new Set(prev);
      if (dirty) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);
  const { guard, prompt } = useUnsavedChanges(edited.size > 0);
  const attributes = useErpResource('entity:ProductAttribute:values-editor', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('ProductAttribute', {
          page,
          size,
          sort: 'attribute_name',
          fields: FIELDS,
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const rows = attributes.data?.items ?? [];
  const term = query.trim().toLowerCase();
  const matches = new Set(
    rows
      .filter(
        (row) =>
          !term ||
          [
            str(row['attribute_name']),
            str(row['attribute_code']),
            ...attributeValueRows(row).map((item) => item.value),
          ].some((value) => value.toLowerCase().includes(term)),
      )
      .map((row) => String(row.id)),
  );
  const templatePath = erpModulePath('catalog', 'attribute-templates');
  return (
    <ErpPage
      size="default"
      icon={ListChecksIcon}
      eyebrow="Catalog"
      title="Attribute values"
      description="The values each attribute offers, such as its sizes or colors. Variants are built from them."
      actions={
        <>
          <RefreshButton
            onClick={attributes.reload}
            loading={attributes.loading}
            updatedAt={attributes.updatedAt}
          />
          {canCreate && (
            <ButtonLink
              to={templatePath}
              onClick={(event) => {
                if (!edited.size || !isPlainClick(event)) return;
                event.preventDefault();
                guard(() => void navigate(templatePath));
              }}
              icon={<ShapesIcon aria-hidden="true" className="size-3.5" />}
            >
              Attribute templates
            </ButtonLink>
          )}
        </>
      }
    >
      <ErpStack>
        {rows.length > 0 && (
          <ErpToolbar
            label="Filter attributes"
            start={
              <SearchField
                label="Find an attribute or value"
                value={query}
                onChange={setQuery}
                className="w-full max-w-xs"
                slashFocus
              />
            }
            end={
              edited.size > 0 ? (
                <span className={chromeText.sm}>{countOf(edited.size, 'unsaved attribute')}</span>
              ) : undefined
            }
          />
        )}
        {rows.length > 0 && matches.size === 0 && (
          <NoMatches title="No matching attributes" query={query} onClear={() => setQuery('')} />
        )}
        {attributes.error && (
          <LoadFailed
            title="Could not load the attributes."
            error={attributes.error}
            onRetry={attributes.reload}
          />
        )}
        {!attributes.data ? (
          attributes.error ? null : (
            <Skeleton className="h-32" ariaLabel="Loading attributes" />
          )
        ) : rows.length === 0 ? (
          <EmptyStatePresentational
            icon={ListChecksIcon}
            title={canCreate ? 'Add your first attribute' : 'No attributes yet'}
            description={
              canCreate
                ? 'Attributes such as size or color hold the values that variants are built from; a template adds a ready-made one.'
                : 'Each attribute shows here with its values once someone adds it.'
            }
          >
            {canCreate && (
              <NewButton noun="attribute" to={`${erpModulePath('catalog', 'attributes')}?new=1`} />
            )}
          </EmptyStatePresentational>
        ) : (
          <ErpGrid as="ul" min="18rem" label="Attributes">
            {rows.map((attribute) => (
              <AttributeValuesCard
                key={String(attribute.id)}
                attribute={attribute}
                canEdit={canEdit}
                hidden={!matches.has(String(attribute.id))}
                onDirty={onDirty}
              />
            ))}
          </ErpGrid>
        )}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
