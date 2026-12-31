import { serviceApiUrl } from '@linearbits/shared/api';

export interface JobsSummary {
  readonly applications?: number;
  readonly savedJobs?: number;
  readonly activeInterviews?: number;
  readonly resumes?: number;
  readonly openRoles?: number;
}

export async function getJobsSummary(signal?: AbortSignal): Promise<JobsSummary | null> {
  try {
    const res = await fetch(serviceApiUrl('jobs', '/api/jobs/summary'), {
      headers: { Accept: 'application/json' },
      credentials: 'include',
      ...(signal ? { signal } : {}),
    });
    if (!res.ok) return null;
    const data = (await res.json()) as JobsSummary | null;
    return data && typeof data === 'object' ? data : null;
  } catch {
    return null;
  }
}
