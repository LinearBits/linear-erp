import { describe, expect, it } from 'vitest';
import { listedWords, publicationWords, turnedOnWords, type PublicationState } from './publication';

const state = (patch: Partial<PublicationState> = {}): PublicationState => ({
  enabled: true,
  version: 3,
  changed: false,
  pending: false,
  ...patch,
});

describe('what of a workflow runs', () => {
  it('never says a workflow runs while it is off', () => {
    expect(publicationWords(state()).label).toBe('Version 3 runs');
    const off = publicationWords(state({ enabled: false }));
    expect(off.label).toBe('Version 3, turned off');
    expect(off.tone).toBe('warn');
    expect(off.detail).toBe('Nothing starts it until you turn it on.');
  });

  it('tells changes from what runs', () => {
    expect(publicationWords(state()).detail).toBe('');
    expect(publicationWords(state({ changed: true })).detail).toBe(
      'Your changes run once you publish them.',
    );
    expect(publicationWords(state({ pending: true })).detail).toBe(
      'Version 3 keeps running until somebody approves the change.',
    );
  });

  it('says that a version waits, also when none runs meanwhile', () => {
    const nothingRuns = 'A version waits until somebody approves it.';
    for (const patch of [{ version: 0 }, { enabled: false }])
      expect(publicationWords(state({ pending: true, ...patch })).detail).toBe(nothingRuns);
  });

  it('knows whether what is saved here has to be published before it runs', () => {
    const waits = (patch: Partial<PublicationState>) => publicationWords(state(patch)).waits;
    expect(waits({})).toBe(false);
    expect(waits({ changed: true })).toBe(true);
    expect(waits({ pending: true })).toBe(true);
    expect(waits({ version: 0 })).toBe(false);
    expect(waits({ version: 0, enabled: false })).toBe(true);
    expect(waits({ enabled: false })).toBe(false);
  });

  // The server runs the saved draft of a workflow that is on and was never published.
  it('warns that saves go live while nothing was published', () => {
    expect(publicationWords(state({ version: 0 })).label).toBe('Runs what is saved');
    expect(publicationWords(state({ version: 0, enabled: false })).label).toBe('Draft');
  });

  it('says what the switch makes run', () => {
    expect(turnedOnWords({ version: 3, changed: false, unsaved: true })).toBe(
      'The workflow is on and runs version 3. Your changes run once you publish them.',
    );
    expect(turnedOnWords({ version: 0, changed: true, unsaved: true })).toBe(
      'The workflow is on and runs what was saved last. Save to run your changes too.',
    );
  });

  it('says in the list whether what is saved runs', () => {
    const published = { enabled: true, publishedRevisionId: 'r1', status: 'published' };
    expect(listedWords(published).label).toBe('Published');
    expect(listedWords({ ...published, status: 'draft' }).label).toBe('Changes not published');
    expect(listedWords({ enabled: true }).label).toBe('Runs what is saved');
    expect(listedWords({ enabled: false }).label).toBe('Draft');
    expect(listedWords({ ...published, waits: true })).toEqual({
      label: 'Waits for approval',
      tone: 'warn',
      waits: true,
      detail: 'The version published last keeps running until somebody approves the change.',
    });
    expect(listedWords({ enabled: false, waits: true }).detail).toBe(
      'A version waits until somebody approves it.',
    );
  });
});
