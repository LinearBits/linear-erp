import { memo, useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowRightIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  Clock3Icon,
  SparklesIcon,
  StarIcon,
} from 'lucide-react';
import { formatDateTime } from '@erp/kit/format';
import type { ProjectSettings } from '../lib/types';
import { tooltipProps } from '../components/app/useTooltip';
import { CardBoundary } from '../components/app/RegionBoundary';
import { subscribeKey } from '../lib/storage';
import { useFontsVersion } from '../hooks/useFontsVersion';
import { resolveLabel } from '../lib/labelRender';
import { MM_TO_PX } from '../lib/units';
import { getLabelSize } from '../catalog/sizes';
import { LabelCanvas } from '../components/label/LabelCanvas';
import {
  ALL_TEMPLATES,
  TEMPLATE_CATEGORIES,
  type LabelTemplate,
} from '@linearbits/label-templates';
import { TemplatePreview } from '../components/label/TemplatePreview';
import { customTemplatePreviewProduct, type CustomTemplate } from '../templates/customTemplates';
import { loadTemplatePreferences, templatePreferencesKey } from '../templates/templatePreferences';
import {
  customTemplateGallerySearch,
  relativeTime,
  suggestTemplates,
  templateGallerySearch,
  type SuggestionReason,
} from './dashboardData';
import { appLink } from './navLink';
import { formatSizeMm } from '../gallery/galleryState';
import type { JSX } from 'react';

const PREVIEW_W = 164;
const PREVIEW_H = 112;

const REASONS: Record<
  SuggestionReason,
  { label: string; icon: typeof StarIcon; className: string }
> = {
  favorite: { label: 'Favourite', icon: StarIcon, className: 'is-favorite' },
  recent: { label: 'Recently used', icon: Clock3Icon, className: 'is-recent' },
  featured: { label: 'Featured', icon: SparklesIcon, className: 'is-featured' },
};

function templateMeta(template: LabelTemplate): string {
  const category =
    TEMPLATE_CATEGORIES.find((entry) => entry.id === template.category)?.name ??
    (template.category === 'labels' ? 'Label printer' : template.category);
  const size = getLabelSize(template.defaultSizeId);
  return size ? `${category} · ${formatSizeMm(size.widthMm, size.heightMm)}` : category;
}

function useRailScroll() {
  const railRef = useRef<HTMLUListElement>(null);
  const [edges, setEdges] = useState({ start: true, end: true });

  useEffect(() => {
    const rail = railRef.current;
    if (!rail) return;
    const update = () => {
      const max = rail.scrollWidth - rail.clientWidth;
      const at = Math.abs(rail.scrollLeft);
      setEdges((current) => {
        const next = { start: at <= 1, end: at >= max - 1 };
        return current.start === next.start && current.end === next.end ? current : next;
      });
    };
    update();
    rail.addEventListener('scroll', update, { passive: true });
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(update);
    observer?.observe(rail);
    return () => {
      rail.removeEventListener('scroll', update);
      observer?.disconnect();
    };
  }, []);

  const railClassName = [
    'dash-rail',
    edges.start ? '' : 'is-clipped-start',
    edges.end ? '' : 'is-clipped-end',
  ]
    .filter(Boolean)
    .join(' ');

  const scrollBy = (direction: 1 | -1) => {
    const rail = railRef.current;
    if (!rail) return;
    const reduce =
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const towardEnd = getComputedStyle(rail).direction === 'rtl' ? -1 : 1;
    rail.scrollBy({
      left: towardEnd * direction * rail.clientWidth * 0.8,
      behavior: reduce ? 'auto' : 'smooth',
    });
  };

  return { railRef, railClassName, edges, scrollBy };
}

function RailControls({
  label,
  edges,
  scrollBy,
}: {
  label: string;
  edges: { start: boolean; end: boolean };
  scrollBy(direction: 1 | -1): void;
}) {
  if (edges.start && edges.end) return null;
  return (
    <div className="dash-rail-controls">
      <button
        type="button"
        className="dash-icon-button dash-icon-button--outlined"
        aria-label={`Scroll ${label} back`}
        tabIndex={edges.start ? -1 : 0}
        {...tooltipProps('Previous')}
        disabled={edges.start}
        onClick={() => scrollBy(-1)}
      >
        <ChevronLeftIcon size={16} strokeWidth={2} aria-hidden="true" className="pt-flip-rtl" />
      </button>
      <button
        type="button"
        className="dash-icon-button dash-icon-button--outlined"
        aria-label={`Scroll ${label} forward`}
        tabIndex={edges.end ? -1 : 0}
        {...tooltipProps('Next')}
        disabled={edges.end}
        onClick={() => scrollBy(1)}
      >
        <ChevronRightIcon size={16} strokeWidth={2} aria-hidden="true" className="pt-flip-rtl" />
      </button>
    </div>
  );
}

export const TemplatesForYou = memo(function TemplatesForYou({
  settings,
}: {
  settings: ProjectSettings;
}) {
  const [preferences, setPreferences] = useState(() => loadTemplatePreferences());
  const { railRef, railClassName, edges, scrollBy } = useRailScroll();

  useEffect(
    () => subscribeKey(templatePreferencesKey(), () => setPreferences(loadTemplatePreferences())),
    [],
  );

  const suggestions = useMemo(() => suggestTemplates(ALL_TEMPLATES, preferences), [preferences]);
  const personal = suggestions.some((entry) => entry.reason !== 'featured');

  return (
    <section className="dash-section dash-o-templates" aria-labelledby="dash-templates-title">
      <div className="dash-section__header">
        <div className="dash-section__heading dash-section__heading--stack">
          <h2 id="dash-templates-title" className="dash-section__title">
            Templates for you
          </h2>
          <p className="dash-section__sub">
            {personal
              ? 'Your favourites and recent picks first, then our best starting points.'
              : 'Hand-picked starting points. Star any template in the gallery to pin it here.'}
          </p>
        </div>
        <div className="dash-tools">
          <RailControls label="templates" edges={edges} scrollBy={scrollBy} />
          <a className="dash-link" {...appLink('templates')}>
            All templates
            <ArrowRightIcon size={14} strokeWidth={2} aria-hidden="true" className="pt-flip-rtl" />
          </a>
        </div>
      </div>
      <ul ref={railRef} className={railClassName} role="list">
        {suggestions.map(({ template, reason }) => {
          const tag = REASONS[reason];
          const Icon = tag.icon;
          return (
            <li key={template.id} className="dash-rail__item">
              <a
                className="dash-tpl"
                {...appLink(
                  template.category === 'labels' ? 'labels' : 'templates',
                  templateGallerySearch(template),
                )}
              >
                <div className="dash-tpl__preview">
                  <CardBoundary name="preview" resetKey={template}>
                    <TemplatePreview
                      template={template}
                      settings={settings}
                      maxWidthPx={PREVIEW_W}
                      maxHeightPx={PREVIEW_H}
                    />
                  </CardBoundary>
                </div>
                <span className="dash-tpl__body">
                  <span
                    className="dash-tpl__name"
                    dir="auto"
                    title={template.name}
                    lang={template.rtl ? 'ar' : undefined}
                  >
                    {template.name}
                  </span>
                  <span className="dash-tpl__meta">{templateMeta(template)}</span>
                  <span className={`dash-tpl__reason ${tag.className}`}>
                    <Icon size={11} strokeWidth={2.2} aria-hidden="true" />
                    {tag.label}
                  </span>
                </span>
              </a>
            </li>
          );
        })}
      </ul>
    </section>
  );
});

const CustomTemplateCard = memo(function CustomTemplateCard({
  template,
  settings,
  now,
}: {
  template: CustomTemplate;
  settings: ProjectSettings;
  now: number;
}) {
  const fontsVersion = useFontsVersion();
  const resolved = useMemo(() => {
    void fontsVersion;
    try {
      return resolveLabel(
        template.data,
        customTemplatePreviewProduct(template, settings.currency),
        { settings, preview: true },
      );
    } catch {
      return null;
    }
  }, [template, settings, fontsVersion]);
  const saved = relativeTime(template.createdAt, now);

  let preview: JSX.Element | null = null;
  if (resolved) {
    const natW = resolved.widthMm * MM_TO_PX;
    const natH = resolved.heightMm * MM_TO_PX;
    const scale = Math.min(PREVIEW_W / natW, PREVIEW_H / natH, 1.4);
    preview = (
      <div className="dash-tpl__canvas" style={{ width: natW * scale, height: natH * scale }}>
        <LabelCanvas resolved={resolved} scale={scale} showImagePlaceholders={false} />
      </div>
    );
  }

  return (
    <a className="dash-tpl" {...appLink('templates', customTemplateGallerySearch(template.name))}>
      <div className="dash-tpl__preview">{preview}</div>
      <span className="dash-tpl__body">
        <span className="dash-tpl__name" dir="auto" title={template.name}>
          {template.name}
        </span>
        <span className="dash-tpl__meta">
          {formatSizeMm(template.size.widthMm, template.size.heightMm)}
          {saved ? (
            <>
              {' · saved '}
              <time dateTime={template.createdAt} title={formatDateTime(template.createdAt)}>
                {saved}
              </time>
            </>
          ) : null}
        </span>
      </span>
    </a>
  );
});

export function MyTemplates({
  templates,
  settings,
  now,
}: {
  templates: CustomTemplate[];
  settings: ProjectSettings;
  now: number;
}) {
  const { railRef, railClassName, edges, scrollBy } = useRailScroll();
  return (
    <section className="dash-section dash-o-mine" aria-labelledby="dash-mine-title">
      <div className="dash-section__header">
        <div className="dash-section__heading">
          <h2 id="dash-mine-title" className="dash-section__title">
            My templates
          </h2>
          <span className="dash-count">{templates.length}</span>
        </div>
        <div className="dash-tools">
          <RailControls label="my templates" edges={edges} scrollBy={scrollBy} />
          <a className="dash-link" {...appLink('templates', customTemplateGallerySearch())}>
            Manage
            <ArrowRightIcon size={14} strokeWidth={2} aria-hidden="true" className="pt-flip-rtl" />
          </a>
        </div>
      </div>
      <ul ref={railRef} className={railClassName} role="list">
        {templates.map((template) => (
          <li key={template.id} className="dash-rail__item">
            <CardBoundary name="template card" resetKey={template}>
              <CustomTemplateCard template={template} settings={settings} now={now} />
            </CardBoundary>
          </li>
        ))}
      </ul>
    </section>
  );
}
