import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { CheckIcon, PlusIcon, ShapesIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import { countOf, formatCount } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpEmpty, ErpGrid, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import {
  ATTRIBUTE_TEMPLATES,
  templateAttribute,
  type AttributeTemplate,
} from '../lib/attributeTemplates';

function TemplateValues({
  template,
  picked,
  onPick,
}: {
  readonly template: AttributeTemplate;
  readonly picked?: readonly string[] | undefined;
  readonly onPick?: ((values: readonly string[]) => void) | undefined;
}) {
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
          {onPick ? (
            <label className="flex items-center gap-1">
              <input
                type="checkbox"
                checked={picked?.includes(v.value)}
                onChange={(event) => {
                  const next = picked ?? [];
                  onPick(
                    event.target.checked
                      ? [...next, v.value]
                      : next.filter((value) => value !== v.value),
                  );
                }}
              />
              {v.value}
            </label>
          ) : (
            v.value
          )}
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
  const [query, setQuery] = useQueryText('q');
  const [custom, setCustom] = useState<ReadonlyMap<string, readonly string[]>>(new Map());
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [created, setCreated] = useState<ReadonlyMap<string, string>>(new Map());
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef);
  const attributes = useErpResource('entity:ProductAttribute:catalog-templates', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('ProductAttribute', {
          page,
          size,
          sort: 'attribute_name',
          fields: ['id', 'attribute_code', 'attribute_name'],
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const codes = useMemo(
    () =>
      new Map([
        ...created,
        ...(attributes.data?.items ?? []).map(
          (a) => [str(a['attribute_code']).toLowerCase(), String(a.id)] as const,
        ),
      ]),
    [attributes.data, created],
  );
  const addedCount = ATTRIBUTE_TEMPLATES.filter((t) => codes.has(t.code)).length;
  const term = query.trim().toLowerCase();
  const shown = ATTRIBUTE_TEMPLATES.filter(
    (template) =>
      (!hideAdded || !attributes.data || !codes.has(template.code)) &&
      (!term ||
        [template.name, template.code, template.hint, ...template.values.map((v) => v.value)].some(
          (value) => value.toLowerCase().includes(term),
        )),
  );
  const canCreate =
    can('productattribute:create') &&
    Boolean(attributes.data && !attributes.data.truncated && !attributes.error);
  const chosen = shown.filter((t) => selected.has(t.id) && !codes.has(t.code));
  const subset = (template: AttributeTemplate) => {
    const values = custom.get(template.id);
    return values
      ? template.values.filter((value) => values.includes(value.value))
      : template.values;
  };
  const changeSelection = (id: string, checked: boolean) => {
    const next = new Set(selected);
    if (checked) next.add(id);
    else next.delete(id);
    setSelected(next);
  };

  const create = async (templates: readonly AttributeTemplate[]) => {
    if (
      busy !== null ||
      !canCreate ||
      templates.some((t) => codes.has(t.code) || subset(t).length === 0)
    )
      return;
    setError(null);
    let completed = 0;
    for (const template of templates) {
      setBusy(template.id);
      try {
        const record = await createEntity(
          'ProductAttribute',
          templateAttribute({ ...template, values: subset(template) }),
        );
        const id = str(record?.id);
        setCreated((prev) => new Map(prev).set(template.code, id));
        completed += 1;
      } catch (err) {
        const reason =
          err instanceof Error && err.message ? err.message : 'Could not add this template.';
        setError(`${template.name}: ${reason}`);
        break;
      }
    }
    invalidateErpResources('entity:ProductAttribute:');
    setBusy(null);
    if (completed) toast.push(`Added ${countOf(completed, 'attribute')}`, 'success');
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
        {attributes.data?.truncated && (
          <ErpFormError>Only some attributes loaded. Refresh before adding templates.</ErpFormError>
        )}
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
            <>
              <SearchField
                label="Find a template or value"
                value={query}
                onChange={setQuery}
                className="w-full max-w-xs"
                slashFocus
              />
              <p className={cn(chromeText.sm, 'tabular-nums text-ink2')}>
                {attributes.data
                  ? `${countOf(ATTRIBUTE_TEMPLATES.length, 'template')} · ${formatCount(addedCount)} added`
                  : countOf(ATTRIBUTE_TEMPLATES.length, 'template')}
              </p>
            </>
          }
          end={
            <>
              <ErpSwitch label="Hide added" checked={hideAdded} onChange={setHideAdded} />
              {chosen.length > 0 && (
                <Btn
                  size="sm"
                  variant="primary"
                  disabled={
                    busy !== null || !canCreate || chosen.some((t) => subset(t).length === 0)
                  }
                  onClick={() => void create(chosen)}
                >
                  Add selected ({formatCount(chosen.length)})
                </Btn>
              )}
            </>
          }
        />
        <div ref={listRef} tabIndex={-1} className="outline-none">
          {shown.length === 0 && term ? (
            <NoMatches title="No matching templates" onClear={() => setQuery('')} query={query} />
          ) : shown.length === 0 ? (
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
                          {`${countOf(subset(template).length, 'value')} · ${template.hint}`}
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
                      ) : codes.has(template.code) ? (
                        <Chip tone="good" icon={<CheckIcon className="size-3" />}>
                          Added
                        </Chip>
                      ) : (
                        <Btn
                          variant="ghost"
                          size="xs"
                          loading={busy === template.id}
                          disabled={
                            (busy !== null && busy !== template.id) ||
                            !canCreate ||
                            subset(template).length === 0
                          }
                          icon={<PlusIcon className="size-3.5" />}
                          onClick={() => void create([template])}
                        >
                          {busy === template.id ? 'Adding…' : 'Add'}
                        </Btn>
                      )}
                    </div>
                    {!codes.has(template.code) && canCreate && (
                      <div className="flex flex-wrap items-center gap-2">
                        <label className={cn(chromeText.sm, 'flex items-center gap-1')}>
                          <input
                            type="checkbox"
                            aria-label={`Select ${template.name}`}
                            checked={selected.has(template.id)}
                            disabled={busy !== null}
                            onChange={(event) => changeSelection(template.id, event.target.checked)}
                          />
                          Select
                        </label>
                        <Btn
                          variant="quiet"
                          size="xs"
                          aria-expanded={custom.has(template.id)}
                          disabled={busy !== null}
                          onClick={() => {
                            const next = new Map(custom);
                            if (next.has(template.id)) next.delete(template.id);
                            else
                              next.set(
                                template.id,
                                template.values.map((value) => value.value),
                              );
                            setCustom(next);
                          }}
                        >
                          {custom.has(template.id) ? 'Reset values' : 'Choose values'}
                        </Btn>
                      </div>
                    )}
                    <fieldset className="m-0 min-w-0 border-0 p-0" disabled={busy !== null}>
                      <TemplateValues
                        template={template}
                        picked={custom.get(template.id)}
                        onPick={
                          custom.has(template.id) && !codes.has(template.code)
                            ? (values) =>
                                setCustom((prev) => new Map(prev).set(template.id, values))
                            : undefined
                        }
                      />
                    </fieldset>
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
