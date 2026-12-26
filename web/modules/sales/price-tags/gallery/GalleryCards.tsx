import { type KeyboardEvent as ReactKeyboardEvent, type ReactNode, useMemo } from 'react';
import { BookmarkPlusIcon, CheckIcon, StarIcon, Trash2Icon } from 'lucide-react';
import { Timestamp } from '@erp/components/Timestamp';
import { formatDate } from '@erp/kit/format';
import type { ProjectSettings } from '../lib/types';
import { getLabelSize } from '../catalog/sizes';
import { tooltipProps } from '../components/app/useTooltip';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { TEMPLATE_SAMPLE_PRODUCT, TemplatePreview } from '../components/label/TemplatePreview';
import { useFontsVersion } from '../hooks/useFontsVersion';
import { resolveLabel } from '../lib/labelRender';
import { MM_TO_PX } from '../lib/units';
import { type CustomTemplate, customTemplatePreviewProduct } from '../templates/customTemplates';
import type { LabelTemplate, TemplateTheme } from '@linearbits/label-templates';
import { formatSizeMm } from './galleryState';
import { isArabicTemplate } from './templateSearch';

export function classNames(...names: Array<string | false | null | undefined>) {
  return names.filter(Boolean).join(' ');
}

function templateSizeLabel(template: LabelTemplate): string | null {
  const size = getLabelSize(template.defaultSizeId);
  return size ? formatSizeMm(size.widthMm, size.heightMm) : null;
}

export function languageLabel(template: LabelTemplate): string {
  if (template.rtl) return 'Arabic, right-to-left';
  return isArabicTemplate(template) ? 'Arabic and English' : 'English';
}

function CustomTemplatePreview({
  template,
  settings,
  maxWidthPx,
  maxHeightPx,
}: {
  template: CustomTemplate;
  settings: ProjectSettings;
  maxWidthPx: number;
  maxHeightPx: number;
}) {
  const fontsVersion = useFontsVersion();
  const resolved = useMemo(() => {
    void fontsVersion;
    const product =
      customTemplatePreviewProduct(template, settings.currency) ?? TEMPLATE_SAMPLE_PRODUCT;
    return resolveLabel(template.data, product, {
      settings,
      preview: true,
    });
  }, [template, settings, fontsVersion]);
  const naturalWidth = resolved.widthMm * MM_TO_PX;
  const naturalHeight = resolved.heightMm * MM_TO_PX;
  const scale = Math.min(maxWidthPx / naturalWidth, maxHeightPx / naturalHeight, 1.4);

  return (
    <div
      className={scale < 0.5 ? 'template-preview template-preview--thumb' : 'template-preview'}
      aria-hidden="true"
      style={{ width: naturalWidth * scale, height: naturalHeight * scale }}
    >
      <LabelCanvas resolved={resolved} scale={scale} className="template-preview__canvas" />
    </div>
  );
}

interface GridItemProps {
  tabbable: boolean;
  hintId: string;
  previewBox: { width: number; height: number };
  registerRef(element: HTMLButtonElement | null): void;
  onGridKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>): void;
  onFocusItem(): void;
}

export function CustomTemplateCard({
  template,
  settings,
  confirming,
  onInsert,
  onAskDelete,
  onCancelDelete,
  onConfirmDelete,
  ...grid
}: GridItemProps & {
  template: CustomTemplate;
  settings: ProjectSettings;
  confirming: boolean;
  onInsert(): void;
  onAskDelete(): void;
  onCancelDelete(): void;
  onConfirmDelete(): void;
}) {
  const dated = formatDate(template.createdAt) !== '';
  return (
    <article
      role="listitem"
      className={classNames(
        'template-card',
        'template-card--custom',
        confirming && 'is-confirming',
      )}
    >
      <button
        ref={grid.registerRef}
        type="button"
        className="template-card__select"
        tabIndex={grid.tabbable ? 0 : -1}
        onClick={onInsert}
        onKeyDown={grid.onGridKeyDown}
        onFocus={grid.onFocusItem}
        aria-label={`Add ${template.name} to the canvas`}
        aria-describedby={grid.hintId}
      >
        <span className="template-card__preview">
          <CustomTemplatePreview
            template={template}
            settings={settings}
            maxWidthPx={grid.previewBox.width}
            maxHeightPx={grid.previewBox.height}
          />
        </span>
        <span className="template-card__body">
          <span className="template-card__title">
            <span className="template-card__name" dir="auto" title={template.name}>
              {template.name}
            </span>
          </span>
          <span className="template-card__sub">
            {dated ? (
              <>
                Saved <Timestamp value={template.createdAt} show="short" />
              </>
            ) : (
              'Saved template'
            )}
          </span>
          <span className="template-card__foot">
            <span className="template-card__tags">
              <span className="template-tag template-tag--saved">
                <BookmarkPlusIcon size={11} aria-hidden="true" /> Mine
              </span>
              <span className="template-tag">
                {formatSizeMm(template.size.widthMm, template.size.heightMm)}
              </span>
            </span>
          </span>
        </span>
      </button>
      <button
        type="button"
        className="template-card__action template-card__action--danger"
        tabIndex={grid.tabbable ? 0 : -1}
        aria-label={`Delete ${template.name}`}
        {...tooltipProps(`Delete ${template.name}`)}
        onClick={onAskDelete}
      >
        <Trash2Icon size={15} aria-hidden="true" />
      </button>
      {confirming ? (
        <div
          className="template-card__confirm"
          role="alertdialog"
          aria-label={`Delete ${template.name}?`}
          onKeyDown={(event) => {
            if (event.key === 'Escape') {
              event.stopPropagation();
              onCancelDelete();
            }
          }}
        >
          <p>Delete this saved template? Designs already made from it stay.</p>
          <div className="template-card__confirm-actions">
            <button
              tabIndex={0}
              type="button"
              className="button button--small"
              onClick={onCancelDelete}
              autoFocus
            >
              Keep
            </button>
            <button
              tabIndex={0}
              type="button"
              className="button button--small button--primary button--danger"
              onClick={onConfirmDelete}
            >
              Delete
            </button>
          </div>
        </div>
      ) : null}
    </article>
  );
}

export function TemplateCard({
  template,
  theme,
  settings,
  active,
  favorite,
  popping,
  onSelect,
  onUse,
  onToggleFavorite,
  onPopEnd,
  ...grid
}: GridItemProps & {
  template: LabelTemplate;
  theme: TemplateTheme;
  settings: ProjectSettings;
  active: boolean;
  favorite: boolean;
  popping: boolean;
  onSelect(trigger: HTMLButtonElement): void;
  onUse(): void;
  onToggleFavorite(): void;
  onPopEnd(): void;
}) {
  const arabic = isArabicTemplate(template);
  const size = templateSizeLabel(template);
  const extraThemes = template.themes.length - 4;
  return (
    <article role="listitem" className={classNames('template-card', active && 'is-active')}>
      <button
        ref={grid.registerRef}
        type="button"
        className="template-card__select"
        tabIndex={grid.tabbable ? 0 : -1}
        aria-pressed={active}
        aria-label={template.name}
        aria-describedby={grid.hintId}
        aria-keyshortcuts="Enter F"
        onClick={(event) => onSelect(event.currentTarget)}
        onDoubleClick={onUse}
        onKeyDown={grid.onGridKeyDown}
        onFocus={grid.onFocusItem}
      >
        <span className="template-card__preview">
          <TemplatePreview
            template={template}
            theme={theme}
            settings={settings}
            maxWidthPx={grid.previewBox.width}
            maxHeightPx={grid.previewBox.height}
          />
        </span>
        <span className="template-card__body">
          <span className="template-card__title">
            <span className="template-card__name" dir="auto" title={template.name}>
              {template.name}
            </span>
            {active ? (
              <span className="template-card__check" aria-hidden="true">
                <CheckIcon size={11} strokeWidth={3} />
              </span>
            ) : null}
          </span>
          <span className="template-card__sub" dir="auto">
            {template.bestFor}
          </span>
          <span className="template-card__foot">
            <span className="template-card__tags">
              {template.category === 'ads' ? (
                <span className="template-tag template-tag--ad">Ad</span>
              ) : null}
              {arabic ? (
                <span className="template-tag template-tag--arabic" lang="ar" dir="rtl">
                  عربي
                </span>
              ) : null}
              {size ? <span className="template-tag">{size}</span> : null}
            </span>
            <span className="template-card__dots" aria-hidden="true">
              {template.themes.slice(0, 4).map((entry) => (
                <span
                  key={entry.id}
                  className={entry.id === theme.id ? 'is-current' : undefined}
                  style={{ background: entry.accent }}
                />
              ))}
              {extraThemes > 0 ? <em>+{extraThemes}</em> : null}
            </span>
          </span>
        </span>
      </button>
      <button
        type="button"
        className={classNames(
          'template-card__action',
          'template-card__favorite',
          favorite && 'is-favorite',
          popping && 'is-popping',
        )}
        tabIndex={grid.tabbable ? 0 : -1}
        aria-pressed={favorite}
        aria-label={`Favourite ${template.name}`}
        {...tooltipProps(favorite ? 'Remove from favourites' : 'Add to favourites', 'f')}
        onClick={onToggleFavorite}
        onAnimationEnd={onPopEnd}
      >
        <StarIcon size={15} aria-hidden="true" />
      </button>
    </article>
  );
}

export function GalleryEmptyState({
  icon,
  title,
  children,
  actions,
}: {
  icon: ReactNode;
  title: string;
  children: ReactNode;
  actions?: ReactNode | undefined;
}) {
  return (
    <div className="template-gallery__empty" role="status">
      <span className="template-gallery__empty-icon" aria-hidden="true">
        {icon}
      </span>
      <h2>{title}</h2>
      <div className="template-gallery__empty-body">{children}</div>
      {actions ? <div className="template-gallery__empty-actions">{actions}</div> : null}
    </div>
  );
}
