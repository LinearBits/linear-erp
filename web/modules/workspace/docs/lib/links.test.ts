import { describe, expect, it } from 'vitest';
import { resolveContentHref, resolveImageSrc } from './links';

const doc = { kind: 'doc', id: 'linear-erp/backend/intro' } as const;

describe('resolveContentHref', () => {
  it('maps Docusaurus doc URLs to reader routes and drops old blog URLs', () => {
    expect(resolveContentHref('/docs/linear-erp/frontend/intro#overview', doc)).toEqual({
      kind: 'route',
      to: '/erp/docs/read/linear-erp/frontend/intro#overview',
    });
    expect(resolveContentHref('/blog/welcome', doc)).toEqual({ kind: 'none' });
    expect(resolveContentHref('/blog', doc)).toEqual({ kind: 'none' });
    expect(resolveContentHref('/blogroll', doc)).toEqual({ kind: 'external', href: '/blogroll' });
  });

  it('resolves relative Markdown links against the doc folder', () => {
    expect(resolveContentHref('./architecture.md', doc)).toEqual({
      kind: 'route',
      to: '/erp/docs/read/linear-erp/backend/architecture',
    });
    expect(resolveContentHref('../frontend/intro.md#overview', doc)).toEqual({
      kind: 'route',
      to: '/erp/docs/read/linear-erp/frontend/intro#overview',
    });
    expect(resolveContentHref('../../../../x.md', doc)).toEqual({ kind: 'none' });
  });

  it('keeps web links external, anchors in page, and drops unsafe schemes', () => {
    expect(resolveContentHref('https://go.dev/', doc)).toEqual({
      kind: 'external',
      href: 'https://go.dev/',
    });
    expect(resolveContentHref('#setup', doc)).toEqual({ kind: 'anchor', id: 'setup' });
    expect(resolveContentHref('javascript:alert(1)', doc)).toEqual({ kind: 'none' });
    expect(resolveContentHref('//evil.example', doc)).toEqual({ kind: 'none' });
  });
});

describe('resolveImageSrc', () => {
  it('allows https and module assets only', () => {
    expect(resolveImageSrc('/erp-apps/docs/a.jpeg')).toBe('/erp-apps/docs/a.jpeg');
    expect(resolveImageSrc('https://example.com/a.png')).toBe('https://example.com/a.png');
    expect(resolveImageSrc('http://example.com/a.png')).toBeUndefined();
    expect(resolveImageSrc('/erp-apps/docs/../secret')).toBeUndefined();
    expect(resolveImageSrc('data:image/svg+xml,<svg/>')).toBeUndefined();
  });
});
