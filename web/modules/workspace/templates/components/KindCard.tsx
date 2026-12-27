import { Link } from 'react-router-dom';
import { EyeIcon, FileCode2Icon, StarIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import { filterTemplates, type KindSummary } from '../lib/catalog';
import type { PreviewTarget } from '../lib/preview';
import { templateRecordPath } from '../lib/requests';
import { DocumentThumbnail } from './DocumentThumbnail';

const LISTED = 4;

/** One document type: what it prints with, its newest templates, and previews. */
export function KindCard({
  summary,
  showInactive,
  query = '',
  onPreview,
}: {
  readonly summary: KindSummary;
  readonly showInactive: boolean;
  /** Narrows the listed templates to those holding these words. */
  readonly query?: string | undefined;
  readonly onPreview: (target: PreviewTarget) => void;
}) {
  const def = summary.defaultTemplate;
  const listed = filterTemplates(summary.templates, '', showInactive, query).slice(0, LISTED);
  const standardTitle = `${summary.label}: standard layout`;
  const prints: PreviewTarget = {
    kind: summary.kind,
    templateId: def?.id ?? null,
    title: def ? def.name : standardTitle,
  };
  return (
    <ErpSection
      id={`kind-${summary.kind}`}
      title={summary.label}
      padded
      className="flex flex-col data-folded:self-start"
      bodyClassName="flex flex-1 flex-col gap-[var(--erp-gap,0.5rem)]"
      actions={
        <Chip tone={def ? 'good' : 'muted'} icon={def ? <StarIcon className="size-3" /> : null}>
          {def ? 'Own default' : 'Standard layout'}
        </Chip>
      }
    >
      <DocumentThumbnail target={prints} />
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Prints with{' '}
        <span className="font-medium text-ink">{def ? def.name : 'the standard layout'}</span>
      </p>
      <div className="flex flex-wrap gap-1.5">
        <Chip tone="accent" mono>
          {countOf(summary.total, 'template')}
        </Chip>
        {summary.total > summary.active && (
          <Chip tone="muted" mono>{`${formatCount(summary.total - summary.active)} inactive`}</Chip>
        )}
      </div>
      {listed.length > 0 && (
        <ul className="flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge">
          {listed.map((t) => (
            <li key={t.id} className="flex items-center gap-2 px-2 py-1.5">
              <Link
                to={templateRecordPath(t.id)}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'min-w-0 flex-1 truncate text-ink hover:text-[var(--eh-ink)]',
                )}
              >
                {t.name}
              </Link>
              {t.isDefault && (
                <StarIcon
                  role="img"
                  aria-label="Default"
                  className="size-3.5 shrink-0 text-[var(--eh)]"
                />
              )}
              {!t.isActive && <span className={cn(chromeText.xs, 'text-ink3')}>Inactive</span>}
              <button
                tabIndex={0}
                type="button"
                aria-label={`Preview ${t.name}`}
                title={`Preview ${t.name}`}
                onClick={() => onPreview({ kind: summary.kind, templateId: t.id, title: t.name })}
                className={cn(
                  focusRing,
                  'grid size-8 shrink-0 place-items-center rounded-[var(--radius)] text-ink3 hover:bg-[var(--eh-soft)] hover:text-[var(--eh-ink)]',
                )}
              >
                <EyeIcon aria-hidden="true" className="size-3.5" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="mt-auto flex flex-wrap gap-2">
        <Btn
          variant="ghost"
          size="xs"
          icon={<EyeIcon className="size-3.5" />}
          onClick={() => onPreview(prints)}
        >
          Preview what prints
        </Btn>
        {def && (
          <Btn
            variant="quiet"
            size="xs"
            icon={<FileCode2Icon className="size-3.5" />}
            onClick={() =>
              onPreview({ kind: summary.kind, templateId: null, title: standardTitle })
            }
          >
            Standard layout
          </Btn>
        )}
      </div>
    </ErpSection>
  );
}
