import { describe, expect, it } from 'vitest';
import {
  canMoveApplication,
  canOpenInterview,
  closingSoon,
  countByStage,
  hireRate,
  inPipeline,
  interviewTitleFor,
  linearJobsOrigin,
  moveTarget,
  perPosting,
  stageChipTone,
  stageFunnel,
  stageTitle,
  toApplication,
  toPosting,
  type Application,
} from './pipeline';

function app(id: string, status: Application['status'], postingId = 'p1'): Application {
  return {
    id,
    candidate: id,
    email: '',
    postingId,
    status,
    appliedDate: null,
    createdAt: '',
    updatedAt: '',
    fromLinearJobs: false,
    jobsHref: null,
  };
}

describe('recruitment pipeline', () => {
  it('offers only the moves the application surface allows', () => {
    expect(canMoveApplication('applied', 'screening')).toBe(true);
    expect(canMoveApplication('applied', 'offer')).toBe(false);
    expect(canMoveApplication('offer', 'hired')).toBe(true);
    expect(canMoveApplication('interview', 'hired')).toBe(false);
    expect(canMoveApplication('hired', 'applied')).toBe(false);
    expect(canMoveApplication('rejected', 'applied')).toBe(true);
    expect(canMoveApplication('bogus', 'applied')).toBe(false);
    expect(moveTarget('offer', 'hired')).toBe('hired');
    expect(moveTarget('offer', 'applied')).toBeNull();
    expect(moveTarget('applied', 'archived')).toBeNull();
    expect(canOpenInterview('screening')).toBe(true);
    expect(canOpenInterview('offer')).toBe(false);
    expect(interviewTitleFor(' Jane ')).toBe('Interview — Jane');
  });

  it('reads applications and postings, dropping unknown stages', () => {
    expect(toApplication({ id: 'a', status: 'archived' })).toBeNull();
    expect(toApplication({ id: 'a', status: 'constructor' })).toBeNull();
    expect(moveTarget('__proto__', 'hired')).toBeNull();
    expect(
      toApplication({ id: 'a', candidate_name: 'Jo', created_at: '2026-11-02T10:00:00Z' }),
    ).toEqual(expect.objectContaining({ status: 'applied', appliedDate: '2026-11-02' }));
    expect(toPosting({ id: 'p', closing_date: '2026-12-01' })?.closingDate).toBe('2026-12-01');
  });

  it('recognizes applications mirrored from Linear Jobs and links only same-origin /jobs/ paths', () => {
    const href = '/jobs/employer/candidates?org=org-1&applicant=sub-1';
    expect(linearJobsOrigin({ id: 'a' })).toBeNull();
    expect(linearJobsOrigin({ id: 'a', external_source: 'csv', resume_url: href })).toBeNull();
    expect(linearJobsOrigin({ id: 'a', external_source: 'linear_jobs', resume_url: href })).toEqual(
      { href },
    );
    expect(
      linearJobsOrigin({
        id: 'a',
        external_source: 'linear_jobs',
        resume_url: 'https://x.test/jobs/',
      }),
    ).toEqual({ href: null });
    expect(
      linearJobsOrigin({ id: 'a', external_source: 'linear_jobs', resume_url: '//x.test/jobs/' }),
    ).toEqual({ href: null });
    expect(linearJobsOrigin({ id: 'a', external_source: 'linear_jobs' })).toEqual({ href: null });
    expect(
      toApplication({
        id: 'a',
        external_source: 'linear_jobs',
        external_id: 'sub-1',
        resume_url: href,
      }),
    ).toEqual(expect.objectContaining({ fromLinearJobs: true, jobsHref: href }));
    expect(toApplication({ id: 'a' })).toEqual(
      expect.objectContaining({ fromLinearJobs: false, jobsHref: null }),
    );
  });

  it('counts stages, the pipeline, the hire rate and applications per posting', () => {
    const apps = [
      app('1', 'applied'),
      app('2', 'interview'),
      app('3', 'hired', 'p2'),
      app('4', 'rejected', 'p2'),
      app('5', 'rejected'),
    ];
    const counts = countByStage(apps);
    expect(inPipeline(counts)).toBe(2);
    expect(hireRate(counts)).toBeCloseTo(1 / 3);
    expect(hireRate(countByStage([app('x', 'applied')]))).toBeNull();
    expect(perPosting(apps).get('p1')).toEqual({ open: 2, total: 3 });
    expect(perPosting(apps).get('p2')).toEqual({ open: 0, total: 2 });
  });

  it('lists open postings closing soon, soonest first', () => {
    const base = { name: 'Role', department: '', location: '', postedDate: null };
    const soon = closingSoon(
      [
        { ...base, id: 'late', status: 'active', closingDate: '2026-12-20' },
        { ...base, id: 'b', status: 'active', closingDate: '2026-12-03' },
        { ...base, id: 'a', status: 'active', closingDate: '2026-11-30' },
        { ...base, id: 'closed', status: 'inactive', closingDate: '2026-11-29' },
        { ...base, id: 'none', status: 'active', closingDate: null },
      ],
      '2026-11-28',
      7,
    );
    expect(soon.map((p) => p.id)).toEqual(['a', 'b']);
  });

  it('names stages and gives neutral ones a muted chip', () => {
    expect(stageTitle('offer')).toBe('Offer');
    expect(stageTitle('archived')).toBe('archived');
    expect(stageChipTone('applied')).toBe('muted');
    expect(stageChipTone('rejected')).toBe('bad');
    expect(stageChipTone('archived')).toBe('muted');
  });

  it('builds the funnel with each stage as a share of the one before', () => {
    const steps = stageFunnel(
      countByStage([
        app('1', 'applied'),
        app('2', 'applied'),
        app('3', 'applied'),
        app('4', 'applied'),
        app('5', 'interview'),
        app('6', 'interview'),
        app('7', 'hired'),
      ]),
    );
    expect(steps.map((s) => s.stage)).toEqual([
      'applied',
      'screening',
      'interview',
      'offer',
      'hired',
    ]);
    expect(steps.map((s) => s.count)).toEqual([4, 0, 2, 0, 1]);
    expect(steps.map((s) => s.ofPrevious)).toEqual([null, 0, null, 0, null]);
    expect(stageFunnel(countByStage([app('1', 'applied'), app('2', 'screening')]))[1]).toEqual({
      stage: 'screening',
      title: 'Screening',
      count: 1,
      ofPrevious: 1,
    });
  });
});
