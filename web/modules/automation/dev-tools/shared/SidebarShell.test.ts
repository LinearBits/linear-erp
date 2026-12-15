/**
 * @vitest-environment happy-dom
 */
import { afterEach, describe, expect, it } from 'vitest';
import {
  buildBackupPayload,
  isPlainObject,
  REMOVE_CONTROL,
  restoreBackupPayload,
  type BackupSectionSpec,
} from './SidebarShell';

const sections: BackupSectionSpec[] = [
  {
    backupKey: 'prefs',
    storageKey: 'test.prefs',
    sanitize: (value) => (isPlainObject(value) ? value : undefined),
  },
  {
    backupKey: 'items',
    storageKey: 'test.items',
    sanitize: (value) => (Array.isArray(value) ? value : undefined),
  },
];

describe('dev-tools SidebarShell backup helpers', () => {
  afterEach(() => {
    window.localStorage.clear();
  });

  it('skips corrupt localStorage entries instead of throwing during backup export', () => {
    window.localStorage.setItem('test.prefs', '{corrupt-json');
    window.localStorage.setItem('test.items', JSON.stringify(['a', 'b']));

    const payload = buildBackupPayload(sections, new Date('2026-12-01T00:00:00Z'));
    expect(payload).toEqual({
      exportedAt: '2026-12-01T00:00:00.000Z',
      items: ['a', 'b'],
    });
  });

  it('rejects malformed backup JSON and filters invalid sections on restore', () => {
    expect(restoreBackupPayload('not-json', sections)).toBe(-1);
    expect(restoreBackupPayload('["array-not-object"]', sections)).toBe(-1);

    const restored = restoreBackupPayload(
      JSON.stringify({ prefs: ['not-an-object'], items: ['x'] }),
      sections,
    );
    expect(restored).toBe(1);
    expect(window.localStorage.getItem('test.prefs')).toBeNull();
    expect(window.localStorage.getItem('test.items')).toBe('["x"]');
  });
});

describe('dev-tools SidebarShell REMOVE_CONTROL', () => {
  it('finds a row remove button by its mark, whatever language its label is in', () => {
    const row = document.createElement('li');
    row.innerHTML =
      '<button type="button" aria-label="Copy Order">c</button>' +
      '<button type="button" aria-label="Entfernen: Order" data-remove="true">x</button>';
    expect(row.querySelector(REMOVE_CONTROL)?.getAttribute('aria-label')).toBe('Entfernen: Order');
  });
});
