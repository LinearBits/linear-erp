import { useMemo } from 'react';
import { CheckIcon, EyeIcon, PencilRulerIcon, PlusIcon, SparklesIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { NoMatches } from '@erp/components/HubParts';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { useInstallStarters } from '../hooks/useInstallStarters';
import { kindLabel, type DocumentKind, type TemplateRow } from '../lib/catalog';
import type { PreviewTarget } from '../lib/preview';
import { customizePath } from '../lib/requests';
import {
  filterStarters,
  STARTER_DOCUMENT_TEMPLATES,
  STARTER_STYLES,
  type StarterDocumentTemplate,
  type StarterStyle,
} from '../lib/starterDocumentTemplates';
import { DocumentThumbnail } from './DocumentThumbnail';

const NO_ROWS: readonly TemplateRow[] = [];
const STYLE_IDS: readonly (StarterStyle | '')[] = STARTER_STYLES.map((style) => style.id);
const styleLabel = (id: StarterStyle) => STARTER_STYLES.find((style) => style.id === id)?.label;
const nameKey = (row: { readonly category: string; readonly name: string }) =>
  `${row.category}:${row.name.trim().toLowerCase()}`;

/** Ready-made layouts drawn as they print: look, add as they are, or change a copy first. */
export function StarterTemplatesSection({
  kind,
  query,
  existing,
  onPreview,
  onInstalled,
  onClear,
}: {
  readonly kind: DocumentKind | '';
  readonly query: string;
  /** The company's templates; undefined until they are read. */
  readonly existing: { readonly rows: readonly TemplateRow[]; readonly total: number } | undefined;
  readonly onPreview: (target: PreviewTarget) => void;
  readonly onInstalled: () => void;
  readonly onClear: () => void;
}) {
  const canCreate = useErpCan()('templates:create') && existing !== undefined;
  const existingRows = existing?.rows ?? NO_ROWS;
  const [style, setStyle] = useQueryParam<StarterStyle | ''>('style', '', { allowed: STYLE_IDS });
  const { install, busy, error } = useInstallStarters({
    rows: existingRows,
    complete: existing !== undefined && existing.total <= existingRows.length,
    onInstalled,
  });
  const shown = useMemo(() => filterStarters({ kind, style, query }), [kind, style, query]);
  const styles = useMemo(() => {
    const found = filterStarters({ kind, style: '', query });
    return [
      { value: '' as StarterStyle | '', label: 'Every style', count: found.length },
      ...STARTER_STYLES.map(({ id, label }) => ({
        value: id as StarterStyle | '',
        label,
        count: found.filter((starter) => starter.style === id).length,
      })).filter((option) => option.count > 0 || option.value === style),
    ];
  }, [kind, query, style]);
  const installed = useMemo(() => new Set(existingRows.map(nameKey)), [existingRows]);
  const missing = STARTER_DOCUMENT_TEMPLATES.filter(
    (starter) =>
      starter.defaultForKind &&
      (!kind || starter.category === kind) &&
      !installed.has(nameKey(starter)),
  );
  const target = (starter: StarterDocumentTemplate): PreviewTarget => ({
    kind: starter.category,
    templateId: null,
    starter: { id: starter.id, content: starter.content },
    title: starter.name,
  });

  return (
    <ErpSection
      id="starter-templates"
      title="Ready-made layouts"
      description="Shown with sample data. Add one as it is, or change a copy in the designer first."
      count={shown.length}
      padded
      actions={
        canCreate && missing.length > 1 ? (
          <Btn
            size="sm"
            variant="quiet"
            icon={<SparklesIcon className="size-3.5" />}
            loading={busy.size > 1}
            disabled={busy.size > 0}
            onClick={() => void install(missing)}
          >
            {`Add one for each document (${missing.length})`}
          </Btn>
        ) : undefined
      }
    >
      {error && <ErpFormError className="mb-3">{error}</ErpFormError>}
      <div className="mb-3">
        <Segments label="Layout style" options={styles} value={style} onChange={setStyle} />
      </div>
      {shown.length === 0 ? (
        <NoMatches
          title="No layout matches"
          hint="Try other words, another document or every style."
          onClear={() => {
            setStyle(null);
            onClear();
          }}
        />
      ) : (
        <ErpGrid min="16rem" fit>
          {shown.map((starter) => {
            const added = installed.has(nameKey(starter));
            return (
              <article
                key={starter.id}
                aria-label={starter.name}
                className="flex flex-col gap-2.5 rounded-[var(--radius)] border border-edge bg-panel p-2.5"
              >
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Preview ${starter.name}`}
                  onClick={() => onPreview(target(starter))}
                  className={cn(focusRing, 'group relative rounded-[var(--radius)] text-start')}
                >
                  <DocumentThumbnail
                    target={target(starter)}
                    className="transition-colors group-hover:border-[var(--eh-line)]"
                  />
                  <span
                    className={cn(
                      chromeText.xs,
                      'absolute end-2 bottom-2 inline-flex items-center gap-1 rounded-full border border-edge bg-panel px-2 py-0.5 text-ink2',
                    )}
                  >
                    <EyeIcon aria-hidden="true" className="size-3" />
                    Preview
                  </span>
                </button>
                <div className="flex flex-1 flex-col gap-1 px-0.5">
                  <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
                    {starter.name}
                  </h3>
                  <p className={cn(chromeText.xs, 'm-0 text-ink2')}>{starter.when}</p>
                  <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{starter.description}</p>
                  <div className="mt-1 flex flex-wrap gap-1.5">
                    <Chip tone="accent">{kindLabel(starter.category)}</Chip>
                    <Chip tone="muted">{styleLabel(starter.style)}</Chip>
                    {added && (
                      <Chip tone="good" icon={<CheckIcon className="size-3" />}>
                        Added
                      </Chip>
                    )}
                  </div>
                </div>
                {canCreate && (
                  <div className="flex flex-wrap gap-1.5 px-0.5">
                    {!added && (
                      <Btn
                        size="xs"
                        variant="ghost"
                        icon={<PlusIcon className="size-3.5" />}
                        loading={busy.has(starter.id)}
                        disabled={busy.size > 0}
                        onClick={() => void install([starter])}
                      >
                        Add template
                      </Btn>
                    )}
                    <ButtonLink
                      size="xs"
                      variant="quiet"
                      to={customizePath(starter.category, starter.id)}
                      icon={<PencilRulerIcon aria-hidden="true" className="size-3.5" />}
                    >
                      Customize a copy
                    </ButtonLink>
                  </div>
                )}
              </article>
            );
          })}
        </ErpGrid>
      )}
    </ErpSection>
  );
}
