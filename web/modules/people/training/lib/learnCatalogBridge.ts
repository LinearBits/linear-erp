import { serviceApiUrl } from '@linearbits/shared/api/request';
import { learnCourseHref, learnTrainingCode } from '@erp/kit/learnTraining';
import { sendJson } from '@erp-platform/api/http';

/**
 * Bridge between Pad's PostgreSQL course catalog (`public.courses`, served via
 * `GET /api/content/catalog?view=index`) and ERP Training (`people.training_courses`).
 *
 * The import dialog lists the catalog; importing posts the chosen course ids
 * to `POST /api/erp/training/learn-courses`, where the server reads the
 * courses from Pad's own catalog and creates `LEARN:<courseId>` courses as the
 * member's workspace account (`training_courses:create`).
 */

export interface LearnCatalogTrainingCourse {
  readonly id: string;
  readonly code: string;
  readonly title: string;
  readonly summary: string;
  readonly family: string;
  readonly topicCount: number;
  readonly itemCount: number;
  readonly problemCount: number;
  readonly estimatedHours: number;
  readonly learnHref: string;
}

export function parseLearnCatalogForTraining(raw: unknown): LearnCatalogTrainingCourse[] {
  if (!Array.isArray(raw)) return [];
  const out: LearnCatalogTrainingCourse[] = [];
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue;
    const rec = entry as Record<string, unknown>;
    const id = typeof rec['id'] === 'string' ? rec['id'].trim() : '';
    const title = typeof rec['title'] === 'string' ? rec['title'].trim() : '';
    if (!id || !title) continue;
    const summary = typeof rec['summary'] === 'string' ? rec['summary'].trim() : '';
    const family = typeof rec['family'] === 'string' ? rec['family'].trim() : '';
    const problemCount =
      typeof rec['problemCount'] === 'number' && Number.isFinite(rec['problemCount'])
        ? Math.max(0, Math.floor(rec['problemCount']))
        : 0;
    const topics = Array.isArray(rec['topics']) ? rec['topics'] : [];
    let itemCount = 0;
    let totalMinutes = 0;
    for (const topic of topics) {
      if (!topic || typeof topic !== 'object') continue;
      const items = Array.isArray((topic as Record<string, unknown>)['items'])
        ? ((topic as Record<string, unknown>)['items'] as unknown[])
        : [];
      for (const item of items) {
        if (!item || typeof item !== 'object') continue;
        itemCount += 1;
        const mins = (item as Record<string, unknown>)['estimatedMinutes'];
        if (typeof mins === 'number' && Number.isFinite(mins) && mins > 0) {
          totalMinutes += mins;
        } else {
          totalMinutes += 20;
        }
      }
    }
    const rawHours = totalMinutes > 0 ? totalMinutes / 60 : Math.max(1, problemCount * 0.5);
    const estimatedHours = Math.max(1, Math.round(rawHours * 2) / 2);

    out.push({
      id,
      code: learnTrainingCode(id),
      title,
      summary,
      family,
      topicCount: topics.length,
      itemCount,
      problemCount,
      estimatedHours,
      learnHref: learnCourseHref(id),
    });
  }
  return out;
}

export async function fetchLearnCatalogForTraining(
  signal?: AbortSignal,
): Promise<readonly LearnCatalogTrainingCourse[]> {
  const res = await fetch(serviceApiUrl('learn', '/api/content/catalog?view=index'), {
    method: 'GET',
    credentials: 'include',
    ...(signal ? { signal } : {}),
  });
  if (!res.ok) {
    throw new Error(`Could not load Linear Learn catalog (${res.status})`);
  }
  const payload = (await res.json()) as unknown;
  return parseLearnCatalogForTraining(payload);
}

export interface ImportedLearnCourse {
  readonly learnCourseId: string;
  readonly trainingCourseId: string;
  readonly courseCode: string;
  readonly name: string;
  readonly created: boolean;
}

/**
 * Imports Learn courses into the open company's training catalog. The server
 * answers 403 when the member's role cannot create training courses there.
 */
export async function importLearnCourses(
  tenantId: string,
  companyId: string,
  courseIds: readonly string[],
): Promise<readonly ImportedLearnCourse[]> {
  const { data } = await sendJson<{ courses?: ImportedLearnCourse[] } | null>(
    '/api/erp/training/learn-courses',
    { method: 'POST', body: { tenantId, companyId, courseIds } },
  );
  return Array.isArray(data?.courses) ? data.courses : [];
}
