import { BookOpenIcon } from 'lucide-react';
import { describe, expect, it } from 'vitest';
import type { NavItem } from '@/lib/chrome/navTypes';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { visibleLearnRail } from './learnRail';

const page = (href: string) => ({ path: href, href, title: href });
const PAGES = [
  '/learn/tech',
  '/learn/memory',
  '/learn/plans',
  '/learn/dojo',
  '/learn/scratch',
  '/learn/analytics',
  '/learn/certifications',
  '/interviews',
];
const modules = [
  { id: 'learn', title: 'Learn', category: 'Learning', icon: BookOpenIcon, pages: PAGES.map(page) },
] as unknown as ErpModuleMenu[];

function rail({
  closed = [] as readonly string[],
  isGuest = false,
  primary = [] as readonly NavItem[],
} = {}) {
  return visibleLearnRail({
    modules,
    canViewPage: (_module, candidate) => !closed.includes(candidate.href ?? ''),
    isGuest,
    registry: { primary: [...primary] },
  });
}
const ids = (groups: ReturnType<typeof rail>) =>
  groups.flatMap((group) => group.items.map(({ id }) => id));

describe('visibleLearnRail', () => {
  it('gives every row its own shortcut letter and address', () => {
    const items = rail().flatMap((group) => group.items);
    expect(new Set(items.map(({ chord }) => chord)).size).toBe(items.length);
    expect(new Set(items.map(({ href }) => href)).size).toBe(items.length);
  });

  it('drops a page whose feature is off, and a group left with none', () => {
    const groups = rail({
      closed: ['/learn/plans', '/learn/analytics', '/learn/certifications'],
    });
    expect(ids(groups)).not.toContain('plans');
    expect(ids(groups)).not.toContain('company-prep');
    expect(groups.map(({ id }) => id)).not.toContain('learn-progress');
  });

  it('locks a page the plan lacks instead of hiding it', () => {
    const item = (id: string, extra: Partial<NavItem> = {}): NavItem => ({
      id,
      label: id,
      icon: BookOpenIcon,
      active: false,
      onSelect: () => {},
      ...extra,
    });
    const locked = rail({
      primary: [item('practice', { menu: [item('dojo', { planLocked: true }), item('plans')] })],
    })
      .flatMap((group) => group.items)
      .filter((entry) => entry.locked)
      .map(({ id }) => id);
    expect(locked).toEqual(['dojos']);
  });
});
