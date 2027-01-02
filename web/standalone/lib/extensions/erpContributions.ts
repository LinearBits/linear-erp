import { defineModule, modulesOf, type PlatformModule } from '@linearbits/sdk';
import { BookOpenIcon, CompassIcon, SparklesIcon } from 'lucide-react';

export interface InstalledPlatformModule {
  readonly source: string;
  readonly module: PlatformModule;
}

export function normalizePackModules(
  modules: Readonly<Record<string, { default: unknown }>>,
): InstalledPlatformModule[] {
  return Object.entries(modules).flatMap(([path, entry]) => {
    const folder = path.split('/').at(-2) ?? '';
    if (folder.startsWith('_')) return [];
    const source = path.replace(/^(?:\.\.\/)+/, 'src/');
    const value = entry.default as { id?: unknown } | undefined;
    if (value && typeof value.id === 'string' && value.id !== folder) {
      throw new Error(
        `${source}: module id "${String(value.id)}" must match its folder "${folder}"`,
      );
    }
    return modulesOf(entry.default, source).map((module) => ({ source, module }));
  });
}

export const installedExtensionModules: readonly InstalledPlatformModule[] = Object.freeze([
  {
    source: '@linearbits/ext-animation-hub',
    module: defineModule({
      id: 'animation-hub',
      suite: 'kernel',
      title: 'Animation Hub',
      description: 'Interactive algorithm animation authoring.',
      icon: SparklesIcon,
      category: 'Learning',
      scope: 'personal',
      featureFlag: 'animation_hub',
      pages: [
        { path: '', href: '/learn/animation-hub', title: 'Animation Hub', icon: SparklesIcon },
      ],
    }),
  },
  {
    source: '@linearbits/ext-course-workbench',
    module: defineModule({
      id: 'course-workbench',
      suite: 'kernel',
      title: 'Course Workbench',
      description: 'Interactive course authoring and preview.',
      icon: CompassIcon,
      category: 'Learning',
      scope: 'both',
      featureFlag: 'ext_course_workbench_enabled',
      pages: [{ path: '', href: '/learn/map', title: 'Course Workbench', icon: CompassIcon }],
    }),
  },
  {
    source: '@linearbits/ext-study-journal',
    module: defineModule({
      id: 'study-journal',
      suite: 'kernel',
      title: 'Study Journal',
      description: 'Personal study notes and review log.',
      icon: BookOpenIcon,
      category: 'Learning',
      scope: 'both',
      featureFlag: 'ext_study_journal_enabled',
      pages: [{ path: '', href: '/learn', title: 'Study Journal', icon: BookOpenIcon }],
    }),
  },
]);

export const installedErpModules: readonly InstalledPlatformModule[] = installedExtensionModules;
