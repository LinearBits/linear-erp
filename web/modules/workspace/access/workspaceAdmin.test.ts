import { describe, expect, it } from 'vitest';
import {
  billingRenewal,
  billingStatus,
  canDeleteWorkspace,
  canMakeWorkspaceAdmin,
  daysUntil,
  formatCents,
  invoiceTone,
  isWorkspaceOwner,
  normalizeCidr,
  parseCidrList,
  parseDomains,
  readMfa,
  readPairingMode,
} from './workspaceAdmin';

describe('workspace administration rules', () => {
  it('lets a workspace admin make another member a workspace admin', () => {
    expect(canMakeWorkspaceAdmin('tenant_admin', false)).toBe(true);
    expect(canMakeWorkspaceAdmin('owner', false)).toBe(true);
    expect(canMakeWorkspaceAdmin('tenant_admin', true)).toBe(false);
    expect(canMakeWorkspaceAdmin('company_admin', false)).toBe(false);
    expect(canMakeWorkspaceAdmin('platform_admin', false)).toBe(false);
    expect(canMakeWorkspaceAdmin(undefined, false)).toBe(false);
  });

  it('normalizes address ranges the way the server stores them', () => {
    expect(normalizeCidr('203.0.113.7')).toBe('203.0.113.7/32');
    expect(normalizeCidr(' 10.0.0.0/8 ')).toBe('10.0.0.0/8');
    expect(normalizeCidr('2001:DB8::/32')).toBe('2001:db8::/32');
    expect(normalizeCidr('2001:db8::1')).toBe('2001:db8::1/128');
    expect(normalizeCidr('256.1.1.1')).toBeNull();
    expect(normalizeCidr('10.0.0.0/33')).toBeNull();
    expect(normalizeCidr('010.0.0.1')).toBeNull();
    expect(normalizeCidr('office')).toBeNull();
    expect(normalizeCidr('1.2.3.4/8/9')).toBeNull();
  });

  it('parses an allow-list, deduplicating and reporting what did not parse', () => {
    expect(parseCidrList('10.0.0.0/8\n10.0.0.0/8, 192.168.1.5\nnope\n\n')).toEqual({
      valid: ['10.0.0.0/8', '192.168.1.5/32'],
      invalid: ['nope'],
    });
  });

  it('parses single sign-on domains', () => {
    expect(parseDomains('@Example.com, example.com sub.acme.co.uk bad_domain')).toEqual({
      valid: ['example.com', 'sub.acme.co.uk'],
      invalid: ['bad_domain'],
    });
  });

  it('reads sign-in policy values and who may change them', () => {
    expect(readMfa('all')).toBe('all');
    expect(readMfa('weird')).toBe('off');
    expect(readPairingMode('admin_only')).toBe('admin_only');
    expect(readPairingMode(undefined)).toBe('any');
    expect(isWorkspaceOwner('tenant_admin')).toBe(true);
    expect(isWorkspaceOwner('company_admin')).toBe(false);
    expect(isWorkspaceOwner(undefined)).toBe(false);
  });

  it('offers deleting the workspace to its owner only, not a platform operator', () => {
    expect(canDeleteWorkspace('tenant_admin')).toBe(true);
    expect(canDeleteWorkspace('owner')).toBe(true);
    expect(canDeleteWorkspace('platform_admin')).toBe(false);
    expect(canDeleteWorkspace('company_admin')).toBe(false);
  });

  it('labels billing states and amounts', () => {
    expect(billingStatus('past_due')).toEqual({ label: 'Payment overdue', tone: 'bad' });
    expect(billingStatus(undefined).label).toBe('No subscription');
    expect(invoiceTone('paid')).toBe('good');
    expect(invoiceTone('draft')).toBe('muted');
    expect(formatCents(123456, 'usd')).toMatch(/1,234\.56/);
    expect(formatCents(5000, 'jpy')).toMatch(/5,000(?![.\d])/);
    expect(formatCents(12345, 'kwd')).toMatch(/12\.345/);
    expect(formatCents(Number.NaN, 'usd')).toMatch(/0\.00/);
    const now = new Date('2026-11-28T12:00:00Z');
    expect(daysUntil('2026-12-01T12:00:00Z', now)).toBe(3);
    expect(daysUntil('2026-11-27T12:00:00Z', now)).toBe(-1);
    expect(daysUntil(null, now)).toBeNull();
  });

  it('says a subscription renews only when its status and cancellation allow it', () => {
    const of = (status: string, cancelAtPeriodEnd = false) =>
      billingRenewal({ status, cancelAtPeriodEnd });
    expect(of('active')).toEqual({ label: 'Renews', hint: 'Renews automatically', ended: false });
    expect(of('trialing').hint).toBe('Renews automatically');
    expect(of('active', true)).toEqual({
      label: 'Ends',
      hint: 'Cancels at period end',
      ended: false,
    });
    expect(of('canceled')).toEqual({ label: 'Ended', hint: 'Will not renew', ended: true });
    expect(of('canceled', true).label).toBe('Ended');
    expect(of('incomplete_expired').ended).toBe(true);
    expect(of('past_due')).toMatchObject({ label: 'Renews', hint: 'Renewal payment is overdue' });
    for (const status of ['unpaid', 'incomplete', 'paused', 'something_new']) {
      expect(of(status).label).toBe('Period ends');
      expect(of(status).hint).not.toBe('Renews automatically');
    }
    expect(billingRenewal(null)).toEqual({ label: 'Renews', hint: undefined, ended: false });
  });
});
