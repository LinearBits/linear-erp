// @vitest-environment happy-dom
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  answers,
  callsOf,
  fails,
  openWorkspace,
  refuse,
  settled,
} from '../pages/ruleServer.testkit';
import { useRuleRoles } from './useRuleRoles';

beforeEach(openWorkspace);
afterEach(cleanup);

async function roles() {
  const { result } = renderHook(() => useRuleRoles());
  await act(settled);
  return result.current;
}

describe('the roles a rule can name', () => {
  it('are the ones every company has, and the company’s own that are in use', async () => {
    answers({
      'list Role': () => [
        { id: '1', name: 'Shift Lead', is_system_role: false, is_active: true },
        { id: '2', name: 'Night Crew', is_system_role: false, is_active: false },
        { id: '3', name: 'Manager', is_system_role: true, is_active: true },
      ],
    });
    const listed = await roles();
    expect(listed).toContainEqual({ value: 'shift_lead', label: 'Shift Lead' });
    expect(listed.filter((role) => role.label === 'Manager')).toHaveLength(1);
    expect(listed.some((role) => role.label === 'Night Crew')).toBe(false);
  });

  it('are the ones every company has when the others cannot be read', async () => {
    answers({ 'list Role': fails('The server is away.') });
    const failed = await roles();
    expect(failed.some((role) => role.value === 'manager')).toBe(true);
    cleanup();
    openWorkspace();
    refuse('roles:view');
    expect(await roles()).toEqual(failed);
    expect(callsOf('list Role')).toBe(0);
  });
});
