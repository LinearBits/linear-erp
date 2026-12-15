import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  learnCourseHrefFromTrainingCode,
  learnCourseIdFromTrainingCode,
  learnProgressLabel,
  learnTrainingCode,
} from '@erp/kit/learnTraining';
import { importLearnCourses, parseLearnCatalogForTraining } from './learnCatalogBridge';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('learnCatalogBridge', () => {
  it('encodes and decodes LEARN:<courseId> training course codes', () => {
    expect(learnTrainingCode('arrays')).toBe('LEARN:arrays');
    expect(learnCourseIdFromTrainingCode('LEARN:arrays')).toBe('arrays');
    expect(learnCourseIdFromTrainingCode('learn:ext-go-foundations')).toBe('ext-go-foundations');
    expect(learnCourseIdFromTrainingCode('ONBOARD-101')).toBeNull();
    expect(learnCourseHrefFromTrainingCode('LEARN:arrays')).toBe('/learn/map/arrays');
    expect(learnProgressLabel('in_progress')).toBe('In progress in Linear Learn');
    expect(learnProgressLabel('assigned')).toBe('Not started in Linear Learn');
  });

  it('normalizes PostgreSQL public.courses catalog index payload into ERP training templates', () => {
    const courses = parseLearnCatalogForTraining([
      {
        id: 'arrays',
        title: 'Arrays & Two Pointers',
        summary: 'Master contiguous memory and pointer invariants.',
        family: 'algorithms',
        problemCount: 12,
        topics: [
          {
            id: 't1',
            title: 'Two Pointers',
            items: [
              { id: 'i1', estimatedMinutes: 45 },
              { id: 'i2', estimatedMinutes: 45 },
            ],
          },
        ],
      },
    ]);
    expect(courses).toHaveLength(1);
    expect(courses[0]).toMatchObject({
      id: 'arrays',
      code: 'LEARN:arrays',
      title: 'Arrays & Two Pointers',
      topicCount: 1,
      itemCount: 2,
      estimatedHours: 1.5,
      learnHref: '/learn/map/arrays',
    });
  });

  it('imports through the server, which reads the course from its own catalog', async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      Response.json({
        courses: [
          {
            learnCourseId: 'arrays',
            trainingCourseId: 'tc-1',
            courseCode: 'LEARN:arrays',
            name: 'Arrays',
            created: true,
          },
        ],
        missing: [],
      }),
    );
    vi.stubGlobal('fetch', fetchMock);

    const imported = await importLearnCourses('tenant-1', 'company-1', ['arrays']);

    expect(imported).toEqual([
      expect.objectContaining({ courseCode: 'LEARN:arrays', created: true }),
    ]);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(String(url)).toContain('/api/erp/training/learn-courses');
    expect(init?.method).toBe('POST');
    expect(JSON.parse(String(init?.body))).toEqual({
      tenantId: 'tenant-1',
      companyId: 'company-1',
      courseIds: ['arrays'],
    });
  });
});
