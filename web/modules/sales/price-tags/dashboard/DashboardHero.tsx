import { ArrowRightIcon, MoonIcon, PlusIcon, SunIcon, SunriseIcon, UploadIcon } from 'lucide-react';
import { formatDateTime } from '@erp/kit/format';
import type { ProjectSettings, ProjectSummary } from '../lib/types';
import { tooltipProps } from '../components/app/useTooltip';
import { greetingFor, greetingLine, pluralize, relativeTime } from './dashboardData';
import { appLink } from './navLink';
import { HeroArt } from './HeroArt';

function GreetingIcon({ hour }: { hour: number }) {
  const greeting = greetingFor(hour);
  const Icon =
    greeting === 'Good morning' ? SunriseIcon : greeting === 'Good afternoon' ? SunIcon : MoonIcon;
  return <Icon size={15} strokeWidth={2} aria-hidden="true" />;
}

/**
 * The dashboard's opening: a greeting, the "New design" call to action, and
 * a way back into the last project (or, on a first run, to import one).
 */
export function DashboardHero({
  now,
  settings,
  lastProject,
  onOpenProject,
  onImport,
}: {
  now: number;
  settings: ProjectSettings;
  lastProject: ProjectSummary | null;
  onOpenProject(id: string): void;
  onImport(): void;
}) {
  return (
    <section className="dash-hero" aria-labelledby="dash-hero-title">
      <div className="dash-hero__copy">
        <p className="dash-hero__greeting">
          <GreetingIcon hour={new Date(now).getHours()} />
          <span dir="auto">{greetingLine(new Date(now), settings.storeName)}</span>
        </p>
        <h2 id="dash-hero-title" className="dash-hero__title">
          What are you making today?
        </h2>
        <p className="dash-hero__lead">
          Shelf tags, hang tags, promo signs and ad posters — designed once, filled from your
          product list, ready to print.
        </p>
        <div className="dash-hero__actions">
          <a
            className="button button--primary dash-cta"
            aria-keyshortcuts="N"
            {...appLink('templates')}
          >
            <PlusIcon size={16} strokeWidth={2.4} aria-hidden="true" />
            New design
            <kbd className="dash-cta__kbd" aria-hidden="true">
              N
            </kbd>
          </a>
          {lastProject ? (
            <button
              type="button"
              className="button dash-cta dash-cta--secondary"
              onClick={() => onOpenProject(lastProject.id)}
              tabIndex={0}
              {...tooltipProps(`Open “${lastProject.name}” in the studio`)}
            >
              <span className="dash-cta__label">
                Continue{' '}
                <span className="dash-cta__name" dir="auto">
                  {lastProject.name}
                </span>
              </span>
              <ArrowRightIcon
                size={16}
                strokeWidth={2.2}
                aria-hidden="true"
                className="pt-flip-rtl"
              />
            </button>
          ) : (
            <button
              tabIndex={0}
              type="button"
              className="button dash-cta dash-cta--secondary"
              onClick={onImport}
            >
              <UploadIcon size={15} strokeWidth={2.2} aria-hidden="true" />
              Import a project file
            </button>
          )}
        </div>
        {lastProject ? (
          <p className="dash-hero__meta">
            Last edited{' '}
            <time dateTime={lastProject.updatedAt} title={formatDateTime(lastProject.updatedAt)}>
              {relativeTime(lastProject.updatedAt, now)}
            </time>{' '}
            · {pluralize(lastProject.labelCount, 'design')}
          </p>
        ) : (
          <p className="dash-hero__meta">
            Pick a template or import a CSV from your product catalog to print.
          </p>
        )}
      </div>
      <HeroArt settings={settings} />
    </section>
  );
}
