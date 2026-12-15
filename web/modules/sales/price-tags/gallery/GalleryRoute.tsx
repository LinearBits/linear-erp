import type { LucideIcon } from 'lucide-react';
import { useLocation } from 'react-router-dom';
import { navigateTo } from '../components/app/appNavigation';
import { StudioFrame } from '../frame/StudioFrame';
import { TemplateGalleryPage } from './TemplateGalleryPage';

/** A template library screen (retail templates or printer labels) in the studio frame. */
export function GalleryRoute({
  mode,
  icon,
  description,
}: {
  mode: 'templates' | 'labels';
  icon: LucideIcon;
  description: string;
}) {
  // Every navigation here opens a fresh gallery, read from its own URL.
  const { key } = useLocation();
  const openEditor = () => navigateTo('editor');
  return (
    <StudioFrame page={mode} icon={icon} description={description} scroll>
      {(banner) => (
        <TemplateGalleryPage
          key={key}
          mode={mode}
          banner={banner}
          onBackToEditor={openEditor}
          onUseTemplate={openEditor}
        />
      )}
    </StudioFrame>
  );
}
