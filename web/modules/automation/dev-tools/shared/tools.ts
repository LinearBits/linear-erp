import {
  BookOpenIcon,
  CalendarClockIcon,
  Clock3Icon,
  FingerprintIcon,
  type LucideIcon,
} from 'lucide-react';

export interface ToolMeta {
  /** Page path below `/erp/dev-tools`. */
  readonly path: string;
  readonly title: string;
  readonly description: string;
  readonly icon: LucideIcon;
}

/** The developer tools, shared by the manifest, the hub, and each tool's page. */
export const TOOLS = {
  cron: {
    path: 'cron',
    title: 'Cron builder',
    description:
      'Read, write and verify cron schedules: live parsing, a week heat grid, next runs, and copy for each platform.',
    icon: CalendarClockIcon,
  },
  epoch: {
    path: 'epoch',
    title: 'Epoch time',
    description:
      'Convert Unix timestamps, compare world clocks, copy production formats, and plan with countdowns and calendars.',
    icon: Clock3Icon,
  },
  uuid: {
    path: 'uuid',
    title: 'UUID forge',
    description: 'Mint, decode, and convert RFC 9562 UUIDs and GUIDs, one at a time or in bulk.',
    icon: FingerprintIcon,
  },
  uuidGuide: {
    path: 'uuid/guide',
    title: 'UUID guide',
    description:
      'UUID versions, anatomy, output formats, collision odds, and answers to common questions.',
    icon: BookOpenIcon,
  },
} as const satisfies Record<string, ToolMeta>;

export const DEV_TOOLS_MODULE_ID = 'dev-tools';
