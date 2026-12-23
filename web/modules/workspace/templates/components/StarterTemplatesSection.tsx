import { useMemo, useState } from 'react';
import { CheckIcon, EyeIcon, PlusIcon, SparklesIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { kindLabel, type DocumentKind, type TemplateRow } from '../lib/catalog';
import {
  STARTER_DOCUMENT_TEMPLATES,
  type StarterDocumentTemplate,
} from '../lib/starterDocumentTemplates';
import type { PreviewTarget } from './PreviewSheet';

export function StarterTemplatesSection({
  kindFilter,
  existingRows,
  onPreview,
  onInstalled,
}: {
  readonly kindFilter: DocumentKind | '';
  readonly existingRows: readonly TemplateRow[];
  readonly onPreview: (target: PreviewTarget) => void;
  readonly onInstalled: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const canCreate = can('templates:create');
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const visible = useMemo(
    () =>
      kindFilter
        ? STARTER_DOCUMENT_TEMPLATES.filter((t) => t.category === kindFilter)
        : STARTER_DOCUMENT_TEMPLATES,
    [kindFilter],
  );

  const installedNames = useMemo(
    () => new Set(existingRows.map((r) => `${r.category}:${r.name.trim().toLowerCase()}`)),
    [existingRows],
  );

  const kindsWithDefault = useMemo(
    () => new Set(existingRows.filter((r) => r.isDefault && r.isActive).map((r) => r.category)),
    [existingRows],
  );

  const missingDefaults = useMemo(
    () =>
      visible.filter(
        (t) =>
          t.defaultForKind && !installedNames.has(`${t.category}:${t.name.trim().toLowerCase()}`),
      ),
    [installedNames, visible],
  );

  const installTemplate = async (tpl: StarterDocumentTemplate) => {
    if (busyId !== null || !canCreate) return;
    setBusyId(tpl.id);
    setError(null);
    try {
      const makeDefault = tpl.defaultForKind === true && !kindsWithDefault.has(tpl.category);
      await createEntity('Template', {
        name: tpl.name,
        category: tpl.category,
        description: tpl.description,
        content: tpl.content,
        is_active: true,
        is_default: makeDefault,
      });
      invalidateErpResources('entity:Template');
      invalidateErpResources('templates:');
      toast.push(
        makeDefault
          ? `Installed ${tpl.name} as ${kindLabel(tpl.category).toLowerCase()} default`
          : `Installed ${tpl.name}`,
        'success',
      );
      onInstalled();
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : `Could not install ${tpl.name}.`,
      );
    } finally {
      setBusyId(null);
    }
  };

  const installMissingDefaults = async () => {
    if (busyId !== null || !canCreate || missingDefaults.length === 0) return;
    setBusyId('__defaults__');
    setError(null);
    let count = 0;
    try {
      for (const tpl of missingDefaults) {
        const makeDefault = !kindsWithDefault.has(tpl.category);
        await createEntity('Template', {
          name: tpl.name,
          category: tpl.category,
          description: tpl.description,
          content: tpl.content,
          is_active: true,
          is_default: makeDefault,
        });
        count += 1;
      }
      invalidateErpResources('entity:Template');
      invalidateErpResources('templates:');
      toast.push(`Installed ${count} starter templates`, 'success');
      onInstalled();
    } catch (err) {
      if (count > 0) {
        invalidateErpResources('entity:Template');
        invalidateErpResources('templates:');
        onInstalled();
      }
      setError(
        err instanceof Error && err.message ? err.message : 'Could not install starter templates.',
      );
    } finally {
      setBusyId(null);
    }
  };

  return (
    <ErpSection
      id="starter-templates"
      title="Predefined starter layouts"
      description="Ready-made Handlebars layouts you can preview on sample data and add in one click."
      count={visible.length}
      padded
      actions={
        canCreate && missingDefaults.length > 1 ? (
          <Btn
            size="sm"
            variant="quiet"
            icon={<SparklesIcon className="size-3.5" />}
            loading={busyId === '__defaults__'}
            disabled={busyId !== null}
            onClick={() => void installMissingDefaults()}
          >
            {`Install ${missingDefaults.length} defaults`}
          </Btn>
        ) : undefined
      }
    >
      {error && <ErpFormError className="mb-3">{error}</ErpFormError>}
      <ErpGrid min="16rem" fit>
        {visible.map((tpl) => {
          const isAdded = installedNames.has(`${tpl.category}:${tpl.name.trim().toLowerCase()}`);
          return (
            <div
              key={tpl.id}
              className="flex flex-col justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel p-3"
            >
              <div className="flex flex-col gap-1">
                <div className="flex flex-wrap items-center justify-between gap-1.5">
                  <span className={cn(chromeText.sm, 'font-semibold text-ink')}>{tpl.name}</span>
                  <Chip tone="muted">{kindLabel(tpl.category)}</Chip>
                </div>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{tpl.description}</p>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <Btn
                  size="sm"
                  variant="quiet"
                  icon={<EyeIcon className="size-3.5" />}
                  onClick={() =>
                    onPreview({
                      kind: tpl.category,
                      templateId: null,
                      inlineContent: tpl.content,
                      title: tpl.name,
                    })
                  }
                >
                  Preview
                </Btn>
                {isAdded ? (
                  <Chip tone="good">
                    <CheckIcon aria-hidden="true" className="me-1 inline size-3" />
                    Installed
                  </Chip>
                ) : (
                  canCreate && (
                    <Btn
                      size="sm"
                      variant="quiet"
                      icon={<PlusIcon className="size-3.5" />}
                      loading={busyId === tpl.id}
                      disabled={busyId !== null}
                      onClick={() => void installTemplate(tpl)}
                    >
                      Add template
                    </Btn>
                  )
                )}
              </div>
            </div>
          );
        })}
      </ErpGrid>
    </ErpSection>
  );
}
