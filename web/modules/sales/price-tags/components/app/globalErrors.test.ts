import { describe, expect, it, vi } from 'vitest';
import { CHUNK_LOAD_MESSAGE } from '../../lib/chunkLoad';
import {
  CHUNK_RELOAD_KEY,
  ERROR_REPEAT_MS,
  UNEXPECTED_ERROR_MESSAGE,
  createErrorReporter,
  errorToastMessage,
  shouldReloadForStaleChunk,
} from './globalErrors';
import { MemoryStorage } from '../../test/memoryStorage';

describe('errorToastMessage', () => {
  it('restates a stale-deploy import failure in plain words', () => {
    expect(
      errorToastMessage(new Error('Failed to fetch dynamically imported module: /a-b12cd.js')),
    ).toBe(CHUNK_LOAD_MESSAGE);
  });

  it('keeps a short message the app itself wrote', () => {
    expect(errorToastMessage(new Error('Export cancelled.'))).toBe('Export cancelled.');
    expect(errorToastMessage('Canvas 2D is not available')).toBe('Canvas 2D is not available');
  });

  it('falls back where the message says nothing a person could use', () => {
    expect(errorToastMessage(new Error(''))).toBe(UNEXPECTED_ERROR_MESSAGE);
    expect(errorToastMessage('Script error.')).toBe(UNEXPECTED_ERROR_MESSAGE);
    expect(errorToastMessage({ nope: true })).toBe(UNEXPECTED_ERROR_MESSAGE);
    expect(errorToastMessage(new Error('x'.repeat(200)))).toBe(UNEXPECTED_ERROR_MESSAGE);
  });
});

describe('createErrorReporter', () => {
  it('shows a burst of the same fault once', () => {
    const show = vi.fn();
    let now = 0;
    const report = createErrorReporter(show, () => now);

    expect(report(new Error('Boom'))).toBe(true);
    expect(report(new Error('Boom'))).toBe(false);
    now = ERROR_REPEAT_MS - 1;
    expect(report(new Error('Boom'))).toBe(false);
    expect(show).toHaveBeenCalledTimes(1);
    expect(show).toHaveBeenCalledWith('Boom');
  });

  it('lets a different fault through straight away', () => {
    const show = vi.fn();
    const report = createErrorReporter(show, () => 0);

    report(new Error('Boom'));
    expect(report(new Error('Other'))).toBe(true);
    expect(show).toHaveBeenNthCalledWith(2, 'Other');
  });

  it('says the same thing again once the quiet period is over', () => {
    const show = vi.fn();
    let now = 0;
    const report = createErrorReporter(show, () => now);

    report(new Error('Boom'));
    now = ERROR_REPEAT_MS;
    expect(report(new Error('Boom'))).toBe(true);
    expect(show).toHaveBeenCalledTimes(2);
  });
});

describe('shouldReloadForStaleChunk', () => {
  const stale = new Error('Failed to fetch dynamically imported module: /x.js');

  it('reloads once for a replaced deploy and never again', () => {
    const session = new MemoryStorage();

    expect(shouldReloadForStaleChunk(stale, session)).toBe(true);
    expect(session.getItem(CHUNK_RELOAD_KEY)).toBe('1');
    expect(shouldReloadForStaleChunk(stale, session)).toBe(false);
    expect(shouldReloadForStaleChunk(stale, session)).toBe(false);
  });

  it('leaves an ordinary error alone', () => {
    expect(shouldReloadForStaleChunk(new Error('Boom'), new MemoryStorage())).toBe(false);
  });

  it('does not reload at all when nothing can remember that it did', () => {
    expect(shouldReloadForStaleChunk(stale, null)).toBe(false);
    const throwing = new MemoryStorage();
    throwing.failWrites = true;
    expect(shouldReloadForStaleChunk(stale, throwing)).toBe(false);
  });
});
