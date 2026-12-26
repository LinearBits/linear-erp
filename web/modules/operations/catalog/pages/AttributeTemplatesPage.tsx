import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { CheckIcon, PlusIcon, ShapesIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpEmpty, ErpGrid, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import {
  ATTRIBUTE_TEMPLATES,
  templateAttribute,
  type AttributeTemplate,
} from '../lib/attributeTemplates';

function TemplateValues({ template }: { readonly template: AttributeTemplate }) {
  return (
    <ul className="m-0 flex list-none flex-wrap gap-1 p-0" aria-label={`${template.name} values`}>
      {template.values.map((v) => (
        <li
          key={v.value}
          className={cn(
            chromeText.tight,
            'inline-flex items-center gap-1 rounded-full border border-edge bg-panel2 px-1.5 py-0.5 text-ink2',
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
        </li>
      ))}
    </ul>
  );
}

/**
 * `/erp/catalog/attribute-templates`: ready-made value lists (colours,
 * sizes, shoe and kids' sizes) saved as attributes in one click (linear-erp
 * `ProductAttributeTemplates`). A template whose code is already an
 * attribute shows as added.
 */
export default function AttributeTemplatesPage() {
  const toast = useToast();
  const can = useErpCan();
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [hideAdded, setHideAdded] = useScreenPref<boolean>('hideAdded', false);
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef);
  const attributes = useErpResource('entity:ProductAttribute:catalog-templates', (signal) =>
    listEntities('ProductAttribute', {
      size: 200,
      fields: ['id', 'attribute_code', 'attribute_name'],
      signal,
    }),
  );
  const codes = useMemo(
    () =>
      new Map((attributes.data?.items ?? []).map((a) => [str(a['attribute_code']), String(a.id)])),
    [attributes.data],
  );
  const addedCount = ATTRIBUTE_TEMPLATES.filter((t) => codes.has(t.code)).length;
  const shown =
    hideAdded && attributes.data
      ? ATTRIBUTE_TEMPLATES.filter((t) => !codes.has(t.code))
      : ATTRIBUTE_TEMPLATES;

  const create = async (template: AttributeTemplate) => {
    if (busy !== null) return;
    setBusy(template.id);
    setError(null);
    try {
      await createEntity('ProductAttribute', templateAttribute(template));
      invalidateErpResources('entity:ProductAttribute:');
      toast.push(
        `${template.name} added with ${countOf(template.values.length, 'value')}`,
        'success',
      );
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : `${template.name} was not added.`,
      );
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpPage
      size="default"
      icon={ShapesIcon}
      eyebrow="Catalog"
      title="Attribute templates"
      description="Start an attribute from a ready-made list of values. Its values then build variants."
      actions={
        <>
          <ButtonLink to={erpModulePath('catalog', 'attribute-values')}>
            Attribute values
          </ButtonLink>
          <ButtonLink to={erpModulePath('catalog', 'attributes')}>All attributes</ButtonLink>
        </>
      }
    >
      <ErpStack>
        {error && <ErpFormError>{error}</ErpFormError>}
        {attributes.error && (
          <LoadFailed
            title="Could not check your attributes."
            error={attributes.error}
            onRetry={attributes.reload}
          />
        )}
        <ErpToolbar
          label="Templates"
          start={
            <p className={cn(chromeText.sm, 'tabular-nums text-ink2')}>
              {attributes.data
                ? `${countOf(ATTRIBUTE_TEMPLATES.length, 'template')} · ${formatCount(addedCount)} added`
                : countOf(ATTRIBUTE_TEMPLATES.length, 'template')}
            </p>
          }
          end={<ErpSwitch label="Hide added" checked={hideAdded} onChange={setHideAdded} />}
        />
        <div ref={listRef} tabIndex={-1} className="outline-none">
          {shown.length === 0 ? (
            <ErpEmpty
              icon={<CheckIcon />}
              title="Every template is added"
              hint="Show the added ones again, or open Attribute values to change their values."
              action={
                <Btn variant="ghost" onClick={() => setHideAdded(false)}>
                  Show added templates
                </Btn>
              }
            />
          ) : (
            <ErpGrid
              as="ul"
              min="18rem"
              label="Templates"
              aria-busy={(!attributes.data && !attributes.error) || undefined}
            >
              {shown.map((template) => {
                const existingId = codes.get(template.code);
                return (
                  <li
                    key={template.id}
                    data-row-key={template.id}
                    className="erp-card flex min-w-0 flex-col gap-2 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)]"
                  >
                    <div className="flex items-start gap-2">
                      <div className="min-w-0 flex-1">
                        <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                          {template.name}
                        </p>
                        <p className={cn(chromeText.xs, 'text-ink3')}>
                          {`${countOf(template.values.length, 'value')} · ${template.hint}`}
                        </p>
                      </div>
                      {!attributes.data ? (
                        attributes.error ? null : (
                          <Skeleton className="h-6 w-16" />
                        )
                      ) : existingId ? (
                        <Link
                          to={`${erpModulePath('catalog', 'attributes')}?record=${encodeURIComponent(existingId)}`}
                          className={cn(focusRing, 'rounded-full')}
                        >
                          <Chip tone="good" icon={<CheckIcon className="size-3" />}>
                            Added
                          </Chip>
                        </Link>
                      ) : (
                        <Btn
                          variant="ghost"
                          size="xs"
                          loading={busy === template.id}
                          disabled={
                            (busy !== null && busy !== template.id) ||
                            !can('productattribute:create')
                          }
                          icon={<PlusIcon className="size-3.5" />}
                          onClick={() => void create(template)}
                        >
                          {busy === template.id ? 'Adding…' : 'Add'}
                        </Btn>
                      )}
                    </div>
                    <TemplateValues template={template} />
                  </li>
                );
              })}
            </ErpGrid>
          )}
        </div>
      </ErpStack>
    </ErpPage>
  );
}
