import type { KeyboardEvent as ReactKeyboardEvent, RefObject } from 'react';
import { ArrowRightIcon, StarIcon, XIcon } from 'lucide-react';
import type { LabelTemplate, TemplateTheme } from '@linearbits/label-templates';
import { SIZE_CATEGORIES } from '../catalog/sizes';
import { tooltipProps } from '../components/app/useTooltip';
import { TemplatePreview } from '../components/label/TemplatePreview';
import type { ProjectSettings } from '../lib/types';
import { classNames, languageLabel } from './GalleryCards';
import { SizeChooser, ThemeSwatches } from './TemplateOptions';
import { filterLabel } from './GalleryToolbar';
import { formatSizeMm, templateSizeFromChoice, type SizeChoice } from './galleryState';

const SIZE_CATEGORY_NAMES = new Map<string, string>(
  SIZE_CATEGORIES.map((entry) => [entry.id, entry.name]),
);

/**
 * The selected template's details: a live preview at the chosen size, its
 * colourways and sizes, facts, and "Use this template". A side panel on wide
 * screens; on a phone, a sheet over the grid with its own backdrop.
 */
export function TemplateDetail({
  template,
  theme,
  choice,
  size,
  settings,
  favorite,
  isLabelsMode,
  isSheet,
  open,
  titleId,
  panelRef,
  closeRef,
  startsNewProject,
  projectName,
  onKeyDown,
  onClose,
  onToggleFavorite,
  onThemeChange,
  onSizeChange,
  onUse,
}: {
  template: LabelTemplate;
  theme: TemplateTheme | undefined;
  choice: SizeChoice;
  size: ReturnType<typeof templateSizeFromChoice>;
  settings: ProjectSettings;
  favorite: boolean;
  isLabelsMode: boolean;
  isSheet: boolean;
  /** The phone sheet is showing. */
  open: boolean;
  titleId: string;
  panelRef: RefObject<HTMLElement | null>;
  closeRef: RefObject<HTMLButtonElement | null>;
  startsNewProject: boolean;
  projectName: string;
  onKeyDown(event: ReactKeyboardEvent<HTMLElement>): void;
  onClose(): void;
  onToggleFavorite(): void;
  onThemeChange(themeId: string): void;
  onSizeChange(choice: SizeChoice): void;
  onUse(): void;
}) {
  const dims = formatSizeMm(size.widthMm, size.heightMm);
  return (
    <>
      {isSheet ? (
        <div
          className={classNames('template-detail-backdrop', open && 'is-open')}
          aria-hidden="true"
          onClick={onClose}
        />
      ) : null}
      <aside
        ref={panelRef}
        className={classNames('template-detail', open && 'is-open')}
        aria-labelledby={titleId}
        role={isSheet ? 'dialog' : undefined}
        aria-modal={open ? true : undefined}
        onKeyDown={onKeyDown}
      >
        {isSheet ? <span className="template-detail__grabber" aria-hidden="true" /> : null}
        <div className="template-detail__scroll">
          <div className="template-detail__stage">
            <TemplatePreview
              template={template}
              theme={theme}
              settings={settings}
              size={size}
              label={`${template.name} preview, ${dims}`}
              maxWidthPx={isSheet ? 260 : 296}
              maxHeightPx={isSheet ? 170 : 240}
            />
            <span className="template-detail__dims">{dims}</span>
          </div>

          <div className="template-detail__header">
            <div className="template-detail__heading">
              <span className="template-detail__eyebrow">
                {filterLabel(template.category, isLabelsMode)}
                {template.category === 'ads' && !template.rtl ? ' · Photo-ready' : ''}
              </span>
              <h2 id={titleId} dir="auto">
                {template.name}
              </h2>
            </div>
            <button
              type="button"
              className={classNames(
                'template-detail__icon-button',
                'template-card__favorite',
                favorite && 'is-favorite',
              )}
              aria-pressed={favorite}
              aria-label={`Favourite ${template.name}`}
              tabIndex={0}
              {...tooltipProps(favorite ? 'Remove from favourites' : 'Add to favourites')}
              onClick={onToggleFavorite}
            >
              <StarIcon size={16} aria-hidden="true" />
            </button>
            {isSheet ? (
              <button
                ref={closeRef}
                type="button"
                className="template-detail__icon-button"
                aria-label="Close details"
                tabIndex={0}
                {...tooltipProps('Close', 'esc')}
                onClick={onClose}
              >
                <XIcon size={16} aria-hidden="true" />
              </button>
            ) : null}
          </div>

          {template.rtl ? (
            <span className="template-detail__badge" lang="ar" dir="rtl">
              قالب عربي جاهز
            </span>
          ) : null}
          <p className="template-detail__description" dir="auto">
            {template.description}
          </p>

          {theme ? (
            <ThemeSwatches template={template} activeTheme={theme} onSelect={onThemeChange} />
          ) : null}
          <SizeChooser template={template} choice={choice} onChange={onSizeChange} />

          <dl className="template-detail__facts">
            <div>
              <dt>Best for</dt>
              <dd dir="auto">{template.bestFor}</dd>
            </div>
            <div>
              <dt>Fits</dt>
              <dd>
                {template.suitedSizes.map((id) => SIZE_CATEGORY_NAMES.get(id) ?? id).join(' · ')}
              </dd>
            </div>
            <div>
              <dt>Language</dt>
              <dd>{languageLabel(template)}</dd>
            </div>
            {template.defaults ? (
              <div>
                <dt>Sample currency</dt>
                <dd>{template.defaults.currency}</dd>
              </div>
            ) : null}
          </dl>
        </div>

        <div className="template-detail__footer">
          <button
            tabIndex={0}
            type="button"
            className="button button--primary template-detail__use"
            onClick={onUse}
          >
            Use this template
            <ArrowRightIcon size={16} aria-hidden="true" className="template-detail__use-arrow" />
          </button>
          <p className="template-detail__footnote">
            {startsNewProject ? (
              'Starts a new project with this design'
            ) : (
              <>
                Adds a new design to <strong dir="auto">{projectName || 'your project'}</strong>
              </>
            )}
          </p>
        </div>
      </aside>
    </>
  );
}
