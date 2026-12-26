import { memo } from 'react';
import type { ProjectSettings } from '../lib/types';
import { getTemplate } from '@linearbits/label-templates';
import { TemplatePreview } from '../components/label/TemplatePreview';

const STACK = [
  { id: 'clearance-sign', w: 170, h: 236, className: 'is-back' },
  { id: 'hangtag-sale', w: 96, h: 170, className: 'is-middle' },
  { id: 'shelf-sale', w: 196, h: 120, className: 'is-front' },
] as const;

export const HeroArt = memo(function HeroArt({ settings }: { settings: ProjectSettings }) {
  return (
    <div className="dash-hero-art" aria-hidden="true">
      <span className="dash-hero-art__glow" />
      {STACK.map((entry) => (
        <div key={entry.id} className={`dash-hero-art__item ${entry.className}`}>
          <TemplatePreview
            template={getTemplate(entry.id)}
            settings={settings}
            maxWidthPx={entry.w}
            maxHeightPx={entry.h}
          />
        </div>
      ))}
    </div>
  );
});
