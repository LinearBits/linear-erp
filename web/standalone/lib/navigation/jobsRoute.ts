import { JOBS_SCHEDULER_SUBPATH, pagePath } from './appRoute';

export const JOBS_LINK_PATHS = {
  home: '/',
  search: '/search',
  companies: '/companies',
  market: '/market',
  salaries: '/market/salaries',
  pipeline: '/pipeline',
  inbox: '/pipeline/inbox',
  interviews: '/pipeline/interviews',
  mockInterviews: '/pipeline/interviews/mock',
  scheduler: JOBS_SCHEDULER_SUBPATH,
  resumes: '/resumes',
  resumeParser: '/resumes?view=parser',
  resumeParserTemplates: '/resumes?view=templates',
  applyAI: '/apply/ai',
  applyProfile: '/apply/profile',
  applyCoverLetters: '/apply/cover-letters',
  applyTemplates: '/apply/templates',
  employer: '/employer',
  workSearch: '/work-search',
  settings: '/settings',
} as const;

export type JobsLinkPage = keyof typeof JOBS_LINK_PATHS;

export function jobsLink(page: JobsLinkPage, query?: Record<string, string>): string {
  const path = JOBS_LINK_PATHS[page];
  const base = path === '/' ? pagePath('jobs') : `${pagePath('jobs')}${path}`;
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) if (value) params.set(key, value);
  const qs = params.toString();
  return qs ? `${base}?${qs}` : base;
}

export function jobsAtCompanyLink(company: string): string {
  return jobsLink('search', { company: company.trim() });
}

export function jobsForSkillLink(skill: string): string {
  return jobsLink('search', { q: skill.trim() });
}
