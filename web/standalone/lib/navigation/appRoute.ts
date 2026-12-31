import { publicAppUrl } from '@linearbits/shared/api/config';
import { createRuntimeToken, type AppRuntime } from '../runtime/appRuntimeTypes';
import { currentAppRuntime } from '../runtime/currentAppRuntime';

export type AppPage =
  | 'about'
  | 'activate'
  | 'admin'
  | 'analytics'
  | 'animation-hub'
  | 'articles'
  | 'book'
  | 'certifications'
  | 'company'
  | 'connect'
  | 'course'
  | 'discord-bot'
  | 'dojo'
  | 'embed-room'
  | 'enterprise'
  | 'enterprise-join'
  | 'enterprise-manage'
  | 'erp'
  | 'experiments'
  | 'extension'
  | 'games'
  | 'help'
  | 'home'
  | 'interview'
  | 'interviews'
  | 'jobs'
  | 'learn'
  | 'learn-memory'
  | 'manage'
  | 'mcp'
  | 'mobile'
  | 'onboarding'
  | 'plans'
  | 'pricing'
  | 'privacy'
  | 'pro'
  | 'profile'
  | 'question-sets'
  | 'redeem'
  | 'reset-password'
  | 'scratch'
  | 'sql-sandbox'
  | 'streak-badge'
  | 'subscribed'
  | 'tech'
  | 'terms'
  | 'verify'
  | 'workspace';

export const JOBS_SCHEDULER_SUBPATH = '/pipeline/scheduler';

const PAGE_SEGMENTS: Readonly<Record<AppPage, string>> = {
  about: 'about',
  activate: 'activate',
  admin: 'admin',
  analytics: 'learn/analytics',
  'animation-hub': 'learn/animation-hub',
  articles: 'learn/articles',
  book: 'book',
  certifications: 'learn/certifications',
  company: 'company',
  connect: 'connect',
  course: 'learn/map',
  'discord-bot': 'integrations/discord',
  dojo: 'learn/dojo',
  'embed-room': 'embed/room',
  enterprise: 'enterprise',
  'enterprise-join': 'enterprise/join',
  'enterprise-manage': 'enterprise/manage',
  erp: 'erp',
  experiments: 'experiments',
  extension: 'ext',
  games: 'games',
  help: 'help',
  home: '',
  interview: 'interview',
  interviews: 'interviews',
  jobs: 'jobs',
  learn: 'learn',
  'learn-memory': 'learn/memory',
  manage: 'manage',
  mcp: 'mcp',
  mobile: 'learn/mobile',
  onboarding: 'start',
  plans: 'learn/plans',
  pricing: 'pricing',
  privacy: 'privacy',
  pro: 'pro',
  profile: 'profile',
  'question-sets': 'learn/questions',
  redeem: 'redeem',
  'reset-password': 'reset-password',
  scratch: 'learn/scratch',
  'sql-sandbox': 'sql-sandbox',
  'streak-badge': 'streak-badge',
  subscribed: 'subscribed',
  tech: 'learn/tech',
  terms: 'terms',
  verify: 'verify',
  workspace: 'learn/studio',
};

const NESTED_PAGES = new Set<AppPage>([
  'admin',
  'articles',
  'book',
  'company',
  'course',
  'dojo',
  'erp',
  'experiments',
  'extension',
  'games',
  'help',
  'interviews',
  'jobs',
  'learn-memory',
  'manage',
  'pro',
  'tech',
  'verify',
]);

const LEGACY_LEARN_PATHS: Readonly<Record<string, AppPage>> = {
  'anki-vs-memory-room': 'home',
  board: 'interview',
  'company-prep': 'plans',
  dojo: 'dojo',
  home: 'home',
  ideas: 'interview',
  mobile: 'mobile',
  plans: 'plans',
  'spaced-repetition': 'home',
  store: 'pricing',
  'vs-coding-drills': 'home',
  'why-you-blank': 'home',
  'why-you-forget': 'home',
  workspace: 'workspace',
};

const PAGE_SEGMENTS_LONGEST_FIRST = (Object.entries(PAGE_SEGMENTS) as [AppPage, string][])
  .filter(([, seg]) => seg !== '')
  .sort((a, b) => b[1].length - a[1].length);

const URL_LISTENERS_TOKEN = createRuntimeToken<Set<() => void>>('standalone/appRoute/listeners');

function listeners(runtime: AppRuntime = currentAppRuntime()): Set<() => void> {
  return runtime.get(URL_LISTENERS_TOKEN, () => new Set());
}

function emitUrlChange(): void {
  for (const fn of [...listeners()]) fn();
}

export function pagePath(page: AppPage): string {
  const seg = PAGE_SEGMENTS[page];
  return seg ? `/${seg}` : '/';
}

export function buildAppUrl(page: AppPage, hashBody = '', search = ''): string {
  const cleanHash = hashBody.replace(/^#/, '');
  const hash = cleanHash ? `#${cleanHash}` : '';
  const qs = search ? (search.startsWith('?') ? search : `?${search.replace(/^\?+/, '')}`) : '';
  return `${pagePath(page)}${qs}${hash}`;
}

function stripSlash(pathname: string): string {
  return (pathname.split(/[?#]/, 1)[0] || '').replace(/^\/+|\/+$/g, '');
}

export function parsePageFromPathname(pathname: string): AppPage | null {
  const rest = stripSlash(pathname);
  if (!rest) return 'home';
  for (const [page, seg] of PAGE_SEGMENTS_LONGEST_FIRST) {
    if (rest === seg) return page;
    if (NESTED_PAGES.has(page) && rest.startsWith(`${seg}/`)) return page;
  }
  return LEGACY_LEARN_PATHS[rest] ?? null;
}

export function isLegacyLearnPathname(pathname: string): boolean {
  return Boolean(LEGACY_LEARN_PATHS[stripSlash(pathname)]);
}

export function subscribeAppUrl(listener: () => void): () => void {
  const set = listeners();
  set.add(listener);
  return () => {
    set.delete(listener);
  };
}

function isLocalErpUrl(target: string): boolean {
  const pathOnly = target.split(/[?#]/, 1)[0] || '/';
  return pathOnly === '/erp' || pathOnly.startsWith('/erp/');
}

function writeHistory(target: string, replace: boolean, state?: unknown): void {
  if (typeof location === 'undefined' || typeof history === 'undefined') return;
  if (!isLocalErpUrl(target) && typeof window !== 'undefined' && import.meta.env.MODE !== 'test') {
    const dest = target.startsWith('/') ? `${publicAppUrl().replace(/\/+$/, '')}${target}` : target;
    if (replace) window.location.replace(dest);
    else window.location.assign(dest);
    return;
  }
  if (replace) history.replaceState(state ?? history.state, '', target);
  else history.pushState(state ?? null, '', target);
  emitUrlChange();
  window.dispatchEvent(new PopStateEvent('popstate'));
}

export function replaceAppUrl(target: string, state?: unknown): void {
  writeHistory(target, true, state);
}

export function pushAppUrl(target: string, state: unknown = null): void {
  writeHistory(target, false, state);
}

export function navigateToAppUrl(url: string, opts?: { replace?: boolean }): void {
  writeHistory(url, opts?.replace === true);
}
