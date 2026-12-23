import { WrenchIcon } from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import { TOOLS } from './shared/tools';

/**
 * Developer tools: the cron builder, the epoch converter, and the UUID forge.
 * Browser-only; no ERP backend module behind them, so always available.
 */
export default defineModule({
  id: 'dev-tools',
  suite: 'automation',
  title: 'Developer tools',
  description: 'Cron expression builder, epoch/timestamp converter, and UUID/GUID forge.',
  icon: WrenchIcon,
  category: 'Automation',
  order: 30,
  scope: 'both',
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'Developer tools',
      icon: WrenchIcon,
      load: () => import('./pages/DevToolsHubPage'),
    },
    {
      path: TOOLS.cron.path,
      title: TOOLS.cron.title,
      icon: TOOLS.cron.icon,
      load: () => import('./pages/CronPage'),
    },
    {
      path: TOOLS.epoch.path,
      title: TOOLS.epoch.title,
      icon: TOOLS.epoch.icon,
      load: () => import('./pages/EpochPage'),
    },
    {
      path: TOOLS.uuid.path,
      title: TOOLS.uuid.title,
      icon: TOOLS.uuid.icon,
      load: () => import('./pages/UuidPage'),
    },
    {
      path: TOOLS.uuidGuide.path,
      title: TOOLS.uuidGuide.title,
      icon: TOOLS.uuidGuide.icon,
      nav: false,
      load: () => import('./pages/UuidGuidePage'),
    },
  ],
});
