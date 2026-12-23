import { countOf } from './format';

/** How much of a workspace a platform plan covers; null is no limit. */
export interface PlanLimits {
  readonly people: number | null;
  readonly companies: number | null;
  readonly tills: number | null;
}

/** "5 people · 2 companies · 3 tills", or "" for a plan without limits. */
export function planCovers(limits: PlanLimits): string {
  return [
    limits.people !== null && countOf(limits.people, 'person', 'people'),
    limits.companies !== null && countOf(limits.companies, 'company', 'companies'),
    limits.tills !== null && countOf(limits.tills, 'till'),
  ]
    .filter(Boolean)
    .join(' · ');
}
