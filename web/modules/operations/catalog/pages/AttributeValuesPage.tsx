import { useState } from 'react';
import { ListChecksIcon, PlusIcon, ShapesIcon, XIcon } from 'lucide-react';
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
import { LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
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
}: {
  readonly attribute: ErpRecord;
  readonly canEdit: boolean;
}) {
  const toast = useToast();
  const name = str(attribute['attribute_name']) || 'Attribute';
  const [saved] = useState(() => attributeValueRows(attribute));
  const [values, setValues] = useState<readonly AttributeValue[]>(saved);
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const dirty = JSON.stringify(values) !== JSON.stringify(saved);

  const add = () => {
    const { added, repeated } = valuesToAdd(values, typed);
    setValues([...values, ...added]);
    setTyped('');
    setError(repeated.length ? `Already listed: ${formatList(repeated)}.` : null);
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      await updateEntity(
        'ProductAttribute',
        String(attribute.id),
        { values: attributeValuesPayload(values) },
        str(attribute['updated_at']) || undefined,
      );
      toast.push(`Saved the ${name} values.`, 'success');
      invalidateErpResources('entity:ProductAttribute:');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The values were not saved.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <li className="erp-card flex min-w-0 flex-col gap-2 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]">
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
        {values.map((v) => (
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
            {canEdit && (
              <Btn
                variant="quiet"
                size="xs"
                aria-label={`Remove ${v.value}`}
                disabled={busy}
                icon={<XIcon className="size-3" />}
                onClick={() => setValues(values.filter((other) => other !== v))}
              />
            )}
          </li>
        ))}
      </ul>
      {values.length === 0 && <p className={cn(chromeText.xs, 'text-ink3')}>No values yet.</p>}
      {canEdit && (
        <>
          <form
            className="flex gap-1.5"
            onSubmit={(e) => {
              e.preventDefault();
              add();
            }}
          >
            <label className="min-w-0 flex-1">
              <span className="sr-only">{`New ${name} values`}</span>
              <input
                className={cn(INPUT_CLS, 'py-1')}
                placeholder="New values, separated by commas"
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
          {error && <ErpFormError>{error}</ErpFormError>}
          {dirty && (
            <div className="flex justify-end gap-1.5">
              <Btn
                variant="quiet"
                size="xs"
                disabled={busy}
                onClick={() => {
                  setValues(saved);
                  setError(null);
                }}
              >
                Discard
              </Btn>
              <Btn variant="primary" size="xs" loading={busy} onClick={() => void save()}>
                {busy ? 'Saving…' : `Save ${name} values`}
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
  return (
    <ErpPage
      size="default"
      icon={ListChecksIcon}
      eyebrow="Catalog"
      title="Attribute values"
      description="The values each attribute offers, such as its sizes or colours. Variants are built from them."
      actions={
        <ButtonLink
          to={erpModulePath('catalog', 'attribute-templates')}
          icon={<ShapesIcon aria-hidden="true" className="size-3.5" />}
        >
          Attribute templates
        </ButtonLink>
      }
    >
      <ErpStack>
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
                key={`${String(attribute.id)}:${str(attribute['updated_at'])}`}
                attribute={attribute}
                canEdit={canEdit}
              />
            ))}
          </ErpGrid>
        )}
      </ErpStack>
    </ErpPage>
  );
}
