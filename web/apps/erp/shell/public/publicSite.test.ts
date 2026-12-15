import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  fetchPublicInterviewSession,
  fetchPublicSharedWorkflow,
  submitDemoRequest,
} from '@erp/platform/publicApi';
import { PUBLIC_FEATURES, getFeatureBySlug } from './data/features';
import { getLegalDocument } from './data/legal';
import { PUBLIC_MODULES, getModuleBySlug } from './data/modules';
import { PRICING_TIERS } from './data/pricing';
import { PUBLIC_SOLUTIONS, getSolutionBySlug } from './data/solutions';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('ERP public site catalog parity', () => {
  it('resolves all product modules, features, solutions, pricing tiers, and legal documents', () => {
    expect(PUBLIC_MODULES.length).toBeGreaterThanOrEqual(18);
    for (const mod of PUBLIC_MODULES) {
      expect(getModuleBySlug(mod.slug)?.id).toBe(mod.id);
      expect(getModuleBySlug(mod.slug.toUpperCase())?.id).toBe(mod.id);
    }

    expect(PUBLIC_FEATURES.length).toBeGreaterThanOrEqual(20);
    for (const feat of PUBLIC_FEATURES) {
      expect(getFeatureBySlug(feat.slug)?.slug).toBe(feat.slug);
    }

    expect(PUBLIC_SOLUTIONS.map((s) => s.slug)).toEqual([
      'retail',
      'wholesale',
      'multi-location',
      'services',
    ]);
    for (const sol of PUBLIC_SOLUTIONS) {
      expect(getSolutionBySlug(sol.slug)?.slug).toBe(sol.slug);
    }

    expect(PRICING_TIERS.length).toBe(3);
    for (const slug of ['privacy', 'terms', 'security', 'cookies']) {
      expect(getLegalDocument(slug)?.slug).toBe(slug);
    }
  });
});

describe('ERP public & guest flow API client', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('calls demo request, interview canvas, and workflow share', async () => {
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ ok: true }))
      .mockResolvedValueOnce(jsonResponse({ data: { id: 'iv-1', title: 'Backend Pair' } }))
      .mockResolvedValueOnce(jsonResponse({ id: 'wf-1', name: 'Order Approval', nodes: [] }));

    const demo = await submitDemoRequest({ name: 'Sam', email: 'sam@acme.io' });
    expect(demo.ok).toBe(true);
    expect(fetchSpy.mock.calls[0]?.[0]).toContain('/api/v1/public/demo-request');

    const iv = await fetchPublicInterviewSession('guest-tok');
    expect(iv.title).toBe('Backend Pair');
    expect(fetchSpy.mock.calls[1]?.[0]).toContain('/api/v1/public/interview-canvas/guest-tok');

    const wf = await fetchPublicSharedWorkflow('share-tok');
    expect(wf.name).toBe('Order Approval');
    expect(fetchSpy.mock.calls[2]?.[0]).toContain('/api/v1/public/workflow/share/share-tok');
  });
});
