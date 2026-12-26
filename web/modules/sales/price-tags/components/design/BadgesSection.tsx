import { memo, useEffect, useId, useMemo, useState } from 'react';
import { CheckIcon } from 'lucide-react';
import type { LabelData, LabelNodeShape, ProjectSettings } from '../../lib/types';
import {
  BADGE_LANGUAGES,
  BADGE_MIME,
  badgeDragPayload,
  badgePreviewData,
  type BadgeDefinition,
  type BadgeId,
  type BadgeLanguage,
} from '../../lib/badges';
import { useFontsVersion } from '../../hooks/useFontsVersion';
import { resolveLabel } from '../../lib/labelRender';
import { MM_TO_PX } from '../../lib/units';
import { useProjectStore } from '../../store/projectStore';
import { LabelCanvas } from '../label/LabelCanvas';
import { subscribeCreateInserts } from './badgeInsert';
import { badgeSections } from './designPanelModel';
import { Note } from './Note';
import type { JSX } from 'react';

const ART_WIDTH_PX = 80;
const ART_HEIGHT_PX = 40;

const SECTIONS = badgeSections();

/**
 * A preview card resolved and drawn like any design, scaled into its
 * thumbnail box. Badges and building blocks both draw through it.
 */
export const PreviewArt = memo(function PreviewArt({
  data,
  settings,
  widthPx,
  heightPx,
}: {
  data: LabelData;
  settings: ProjectSettings;
  widthPx: number;
  heightPx: number;
}): JSX.Element {
  const fontsVersion = useFontsVersion();
  const resolved = useMemo(() => {
    void fontsVersion;
    return resolveLabel(data, null, { settings, preview: true });
  }, [data, fontsVersion, settings]);
  const naturalWidth = resolved.widthMm * MM_TO_PX;
  const naturalHeight = resolved.heightMm * MM_TO_PX;
  const scale = Math.min(widthPx / naturalWidth, heightPx / naturalHeight);
  return <LabelCanvas resolved={resolved} scale={scale} showImagePlaceholders={false} />;
});

const BadgeArt = memo(function BadgeArt({
  id,
  language,
  settings,
}: {
  id: BadgeId;
  language: BadgeLanguage;
  settings: ProjectSettings;
}): JSX.Element {
  const data = useMemo(
    () => badgePreviewData(id, language, settings.brandColors),
    [id, language, settings.brandColors],
  );
  return (
    <span className="design-panel__badge-art" aria-hidden="true">
      <PreviewArt data={data} settings={settings} widthPx={ART_WIDTH_PX} heightPx={ART_HEIGHT_PX} />
    </span>
  );
});

interface BadgesSectionProps {
  activeNode: LabelNodeShape | null;
  disabledHint: string;
  /** Wording of the badges, chosen above for them and the building blocks. */
  language: BadgeLanguage;
  /** Inserts the badge into the design the panel targets; false when none. */
  onAdd(id: BadgeId, language: BadgeLanguage): boolean;
}

export function BadgesSection({
  activeNode,
  disabledHint,
  language,
  onAdd,
}: BadgesSectionProps): JSX.Element {
  const baseId = useId();
  const settings = useProjectStore((state) => state.settings);
  const [added, setAdded] = useState<BadgeId | null>(null);
  const [dragging, setDragging] = useState<BadgeId | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (added === null) return;
    const timer = window.setTimeout(() => setAdded(null), 1400);
    return () => window.clearTimeout(timer);
  }, [added]);

  useEffect(
    () =>
      subscribeCreateInserts((insert) => {
        if (insert.kind === 'badge') setAdded(insert.id);
      }),
    [],
  );

  const languageTitle = BADGE_LANGUAGES.find((option) => option.value === language)?.title ?? '';

  const add = (badge: BadgeDefinition) => {
    if (!onAdd(badge.id, language)) {
      setError('Select a design first, then add the badge.');
      return;
    }
    setError(null);
  };

  return (
    <>
      {SECTIONS.map((section) => (
        <div key={section.id} className="design-panel__badge-group">
          <h3 id={`${baseId}-${section.id}`} className="design-panel__badge-heading">
            {section.title}
          </h3>
          <ul className="design-panel__badge-grid" aria-labelledby={`${baseId}-${section.id}`}>
            {section.badges.map((badge) => {
              const isAdded = added === badge.id;
              const wording = badge.bilingualOnly ? 'Arabic over English' : languageTitle;
              return (
                <li key={badge.id}>
                  <button
                    tabIndex={!activeNode ? -1 : 0}
                    type="button"
                    className={`design-panel__badge${dragging === badge.id ? ' is-dragging' : ''}${isAdded ? ' is-added' : ''}`}
                    draggable={Boolean(activeNode)}
                    disabled={!activeNode}
                    title={
                      activeNode
                        ? `Add ${badge.name} to ${activeNode.data.name} — or drag to place it`
                        : disabledHint
                    }
                    aria-label={
                      activeNode
                        ? `${badge.name}, ${wording}: ${badge.description}`
                        : `${badge.name} (select a design first)`
                    }
                    onDragStart={(event) => {
                      event.dataTransfer.effectAllowed = 'copy';
                      event.dataTransfer.setData(BADGE_MIME, badgeDragPayload(badge.id, language));
                      setDragging(badge.id);
                    }}
                    onDragEnd={() => setDragging(null)}
                    onClick={() => add(badge)}
                  >
                    <BadgeArt id={badge.id} language={language} settings={settings} />
                    <span className="design-panel__badge-name">{badge.name}</span>
                    {isAdded ? (
                      <CheckIcon
                        className="design-panel__badge-added"
                        size={13}
                        strokeWidth={3}
                        aria-hidden="true"
                      />
                    ) : (
                      <kbd className="design-panel__block-kbd" aria-hidden="true">
                        ↵
                      </kbd>
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
      {error ? (
        <Note tone="error" onDismiss={() => setError(null)}>
          {error}
        </Note>
      ) : null}
    </>
  );
}
