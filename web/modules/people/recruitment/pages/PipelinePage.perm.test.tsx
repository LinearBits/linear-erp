// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import PipelinePage from './PipelinePage';

const { loadApplications, loadPostings } = vi.hoisted(() => ({
  loadApplications: vi.fn(),
  loadPostings: vi.fn(),
}));

vi.mock('../lib/data', () => ({
  createInterviewSession: vi.fn(),
  loadApplications: (...args: unknown[]) => loadApplications(...args),
  loadPostings: (...args: unknown[]) => loadPostings(...args),
}));

vi.mock('@erp/hooks/useErpSession', async (original) => ({
  ...(await original<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (perm?: string) => perm !== 'job_postings:view',
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (!key) {
      return { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() };
    }
    if (key.includes('JobPosting')) {
      return {
        data: undefined,
        error: 'Forbidden',
        errorStatus: 403,
        loading: false,
        reload: vi.fn(),
      };
    }
    return {
      data: {
        rows: [
          {
            id: 'a1',
            candidate: 'Ada Lovelace',
            email: 'ada@example.com',
            postingId: 'p1',
            status: 'applied',
            appliedDate: null,
            createdAt: '2026-12-01T10:00:00Z',
            updatedAt: '2026-12-01T10:00:00Z',
            fromLinearJobs: false,
            jobsHref: null,
          },
        ],
        total: 1,
      },
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
    };
  },
}));

beforeEach(() => {
  loadApplications.mockReset();
  loadPostings.mockReset();
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('PipelinePage permission gating', () => {
  it('omits the Opening filter and does not fetch JobPosting when job_postings:view is denied', () => {
    render(
      <MemoryRouter initialEntries={['/erp/recruitment/pipeline']}>
        <PipelinePage />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'Ada Lovelace' })).toBeTruthy();
    expect(screen.queryByRole('combobox', { name: 'Opening' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Retry openings' })).toBeNull();
    expect(loadPostings).not.toHaveBeenCalled();
  });
});
