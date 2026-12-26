import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ call: vi.fn(), create: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.call,
  createEntity: mocks.create,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));

import { campaignsSurface } from '../surfaces/campaignsSurface';
import {
  fetchMailPreview,
  fetchPeople,
  fetchProgress,
  mailKey,
  peopleKey,
  shareOf,
} from './campaigns';

const signal = new AbortController().signal;
afterEach(() => vi.clearAllMocks());

describe('What a campaign page asks the server', () => {
  it('reads a campaign from before the counts as one that counted nothing', async () => {
    mocks.call.mockResolvedValue({ status: 'sent', waiting_for: '', unsubscribed: 0 });
    expect(await fetchProgress('m1', signal)).toEqual({
      status: 'sent',
      waiting_for: '',
      unsubscribed: 0,
      people: {},
      counted: false,
      opened: 0,
      clicked: 0,
      links: [],
    });
  });

  it('asks for who opened it only when asked to', async () => {
    mocks.call.mockResolvedValue({ people: null });
    expect(await fetchPeople('m1', '', '', 0, 25, signal)).toEqual({ people: [], total: 0 });
    expect(mocks.call).toHaveBeenLastCalledWith(
      'listCampaignPeople',
      { campaign_id: 'm1', limit: 25, offset: 0 },
      signal,
    );
    await fetchPeople('m1', 'sent', 'clicked', 25, 25, signal);
    expect(mocks.call).toHaveBeenLastCalledWith(
      'listCampaignPeople',
      { campaign_id: 'm1', limit: 25, offset: 25, status: 'sent', read: 'clicked' },
      signal,
    );
    expect(peopleKey('m1', 'sent', 'clicked', 1)).not.toBe(peopleKey('m1', 'sent', 'opened', 1));
  });

  it('asks the server for the email, and again once the campaign is saved', async () => {
    mocks.call.mockResolvedValue({ subject: 'S', html: '<p>x</p>', counted: true });
    await fetchMailPreview('m1', signal);
    expect(mocks.call).toHaveBeenCalledWith('previewCampaignMail', { campaign_id: 'm1' }, signal);
    expect(mailKey('m1', '2026-01-01')).not.toBe(mailKey('m1', '2026-01-02'));
  });

  it('works out a share without dividing by nothing', () => {
    expect(shareOf(2, 8)).toBe(25);
    expect(shareOf(2, 0)).toBe(0);
  });
});

describe('The form of a campaign', () => {
  const field = (key: string) => campaignsSurface.fields.find((f) => f.key === key);

  it('counts opens and clicks unless switched off, and says how rough opens are', () => {
    const counts = field('track_engagement');
    expect(counts?.type).toBe('boolean');
    expect(counts?.label).toBe('Count opens and clicks');
    expect(counts?.defaultValue).toBe(true);
    expect(counts?.editableIn).toEqual(['draft']);
    expect(counts?.hint).toMatch(/rough count: some mail apps block pictures/);
  });

  it('says how to write bold, lists and links under the message', () => {
    const hint = field('message')?.hint ?? '';
    for (const mark of [
      '**bold**',
      '*italic*',
      '# Heading',
      '- list',
      '[words](https://address)',
      '{name}',
    ])
      expect(hint).toContain(mark);
  });
});
