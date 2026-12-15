import { describe, expect, it } from 'vitest';
import {
  companyProfilePath,
  errorText,
  isRefused,
  modulesOn,
  readTimes,
  unreadableHint,
} from './common';

describe('settings helpers', () => {
  it('treats no codes and an unknown module list as on', () => {
    expect(modulesOn(undefined, ['pos'])).toBe(true);
    expect(modulesOn(new Set(), ['pos'])).toBe(true);
    expect(modulesOn(new Set(['sales']), [])).toBe(true);
    expect(modulesOn(new Set(['sales']), ['pos', 'sales'])).toBe(true);
    expect(modulesOn(new Set(['sales']), ['pos'])).toBe(false);
  });

  it('links the company profile record when there is one', () => {
    expect(companyProfilePath(undefined)).toBe('/erp/settings/companies');
    expect(companyProfilePath('a b')).toBe('/erp/settings/companies?record=a%20b');
  });

  it('reads an error message or falls back', () => {
    expect(errorText(new Error('Nope'), 'Failed')).toBe('Nope');
    expect(errorText(new Error(''), 'Failed')).toBe('Failed');
    expect(errorText('text', 'Failed')).toBe('Failed');
  });

  it('says a refused read is no access and any other failure could not load', () => {
    expect(unreadableHint(403)).toBe('No access');
    expect(unreadableHint(401)).toBe('No access');
    expect(unreadableHint(500)).toBe('Could not load');
    expect(unreadableHint(null)).toBe('Could not load');
    expect(isRefused(403)).toBe(true);
    expect(isRefused(404)).toBe(false);
  });

  it('waits for every read but a refused one', () => {
    expect(
      readTimes([
        { updatedAt: 3000, errorStatus: null },
        { updatedAt: null, errorStatus: 403 },
        { updatedAt: null, errorStatus: 500 },
        { updatedAt: 1000, errorStatus: 401 },
      ]),
    ).toEqual([3000, null]);
    expect(readTimes([])).toEqual([]);
  });

  it('leaves a refused read out while a reload of it is in flight', () => {
    expect(
      readTimes([
        { updatedAt: 3000, errorStatus: null },
        { updatedAt: null, errorStatus: null, lastErrorStatus: 403 },
        { updatedAt: null, errorStatus: null, lastErrorStatus: 500 },
      ]),
    ).toEqual([3000, null]);
  });
});
