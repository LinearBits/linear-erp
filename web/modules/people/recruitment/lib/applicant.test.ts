import { describe, expect, it } from 'vitest';
import type { ApplicantHandoff } from '@/lib/resume/applicantHandoff';
import { applicantDraft, applicantPayload, resumeLinkOptions } from './applicant';

const handoff: ApplicantHandoff = {
  candidateName: ' Maya Chen ',
  candidateEmail: 'Maya.Chen@Example.com',
  notes: 'Senior Product Engineer\nSkills: TypeScript, React',
  resumeLinks: ['linkedin.com/in/mayachen', 'mayachen.dev', 'not a link', 'mayachen.dev'],
  source: 'maya.pdf',
};

describe('applicant from a handed-over résumé', () => {
  it('fills only fields the JobApplication entity has', () => {
    const draft = applicantDraft(handoff, '2026-11-29');
    expect(draft).toEqual({
      candidate_name: 'Maya Chen',
      candidate_email: 'maya.chen@example.com',
      job_posting_id: '',
      applied_date: '2026-11-29',
      resume_url: '',
      description: 'Senior Product Engineer\nSkills: TypeScript, React',
    });
  });

  it('refuses what the server would refuse and normalizes the rest', () => {
    const draft = applicantDraft(handoff, '2026-11-29');
    expect(applicantPayload(draft)).toEqual({
      error: 'Choose the opening this application is for.',
      field: 'job_posting_id',
    });
    expect(applicantPayload({ ...draft, candidate_name: ' ' })).toEqual({
      error: 'Add the candidate’s name.',
      field: 'candidate_name',
    });
    expect(applicantPayload({ ...draft, job_posting_id: 'p1', candidate_email: 'nope' })).toEqual({
      error: 'Add a valid email address for the candidate.',
      field: 'candidate_email',
    });
    expect(applicantPayload({ ...draft, job_posting_id: 'p1', resume_url: 'not a link' })).toEqual({
      error: 'The résumé link must be a web address (https://…).',
      field: 'resume_url',
    });
    const ok = applicantPayload({
      ...draft,
      job_posting_id: 'p1',
      candidate_email: ' Maya.Chen@Example.com ',
      resume_url: 'mayachen.dev/cv.pdf',
    });
    expect('body' in ok && ok.body).toMatchObject({
      candidate_name: 'Maya Chen',
      candidate_email: 'maya.chen@example.com',
      job_posting_id: 'p1',
      applied_date: '2026-11-29',
      resume_url: 'https://mayachen.dev/cv.pdf',
    });
  });

  it('offers the résumé’s own web links once each', () => {
    expect(resumeLinkOptions(handoff)).toEqual([
      'https://linkedin.com/in/mayachen',
      'https://mayachen.dev/',
    ]);
  });

  it('rejects credential-bearing links and invalid application dates', () => {
    const draft = { ...applicantDraft(handoff, '2026-11-29'), job_posting_id: 'p1' };
    expect(
      applicantPayload({ ...draft, resume_url: 'https://name:pass@example.com/cv' }),
    ).toMatchObject({ field: 'resume_url' });
    expect(applicantPayload({ ...draft, applied_date: '2026-02-30' })).toMatchObject({
      field: 'applied_date',
    });
  });
});
