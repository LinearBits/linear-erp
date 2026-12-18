import { describe, expect, it } from 'vitest';
import { buildWorkspaceSubdomainUrl, extractWorkspaceSubdomain } from './workspaceSubdomain';

describe('extractWorkspaceSubdomain', () => {
  it('extracts slugs from hosted base domains and localhost', () => {
    expect(extractWorkspaceSubdomain('shop-alpha.linearbits.com', 'linearbits.com')).toBe(
      'shop-alpha',
    );
    expect(extractWorkspaceSubdomain('shop-beta.localhost', 'linearbits.com')).toBe('shop-beta');
    expect(extractWorkspaceSubdomain('bakery.localhost')).toBe('bakery');
    expect(extractWorkspaceSubdomain('roasters.example.org')).toBe('roasters');
  });

  it('returns null for apex domains, localhost, IPs, and reserved subdomains', () => {
    expect(extractWorkspaceSubdomain('linearbits.com', 'linearbits.com')).toBeNull();
    expect(extractWorkspaceSubdomain('localhost')).toBeNull();
    expect(extractWorkspaceSubdomain('127.0.0.1')).toBeNull();
    expect(extractWorkspaceSubdomain('www.linearbits.com', 'linearbits.com')).toBeNull();
    expect(extractWorkspaceSubdomain('api.linearbits.com', 'linearbits.com')).toBeNull();
    expect(extractWorkspaceSubdomain('app.localhost')).toBeNull();
  });
});

describe('buildWorkspaceSubdomainUrl', () => {
  it('builds https URLs for hosted base domains', () => {
    expect(
      buildWorkspaceSubdomainUrl('shop-alpha', '/erp/pos/terminal', {
        baseDomain: 'linearbits.com',
      }),
    ).toBe('https://shop-alpha.linearbits.com/erp/pos/terminal');
  });

  it('preserves protocol and port for localhost development', () => {
    expect(
      buildWorkspaceSubdomainUrl('shop-beta', '/erp', {
        origin: 'http://localhost:5173',
      }),
    ).toBe('http://shop-beta.localhost:5173/erp');
    expect(
      buildWorkspaceSubdomainUrl('shop-beta', '/erp/pos/terminal', {
        origin: 'http://shop-alpha.localhost:5173',
      }),
    ).toBe('http://shop-beta.localhost:5173/erp/pos/terminal');
  });

  it('rejects invalid slugs and raw IP origins', () => {
    expect(buildWorkspaceSubdomainUrl('a', '/erp', { baseDomain: 'linearbits.com' })).toBeNull();
    expect(
      buildWorkspaceSubdomainUrl('bad slug!', '/erp', { origin: 'http://localhost:5173' }),
    ).toBeNull();
    expect(
      buildWorkspaceSubdomainUrl('shop-alpha', '/erp', { origin: 'http://127.0.0.1:5173' }),
    ).toBeNull();
  });
});
