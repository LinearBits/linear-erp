import fs from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import { MODULE_DOC_IDS, PAGE_DOC_IDS, moduleDocsHref } from './moduleDocs';

const WEB_ROOT = path.resolve(__dirname, '../../..');
const DOCS_DIR = path.join(WEB_ROOT, 'modules/workspace/docs/content/docs');
const MODULES_DIR = path.join(WEB_ROOT, 'modules');

function docExists(docId: string): boolean {
  return fs.existsSync(path.join(DOCS_DIR, `${docId}.md`));
}

function discoverModuleIds(): string[] {
  const ids: string[] = [];
  for (const domain of fs.readdirSync(MODULES_DIR)) {
    const domainDir = path.join(MODULES_DIR, domain);
    if (!fs.statSync(domainDir).isDirectory()) continue;
    for (const mod of fs.readdirSync(domainDir)) {
      const manifest = path.join(domainDir, mod, 'module.ts');
      if (!fs.existsSync(manifest)) continue;
      const src = fs.readFileSync(manifest, 'utf8');
      const matches = [...src.matchAll(/^  id:\s*['"]([^'"]+)['"]/gm)];
      const id = matches.at(-1)?.[1];
      if (id) ids.push(id);
    }
  }
  return ids.sort();
}

describe('moduleDocs', () => {
  it('maps every ERP module to an existing doc file (or hides docs on the docs module)', () => {
    const missing: string[] = [];
    for (const id of discoverModuleIds()) {
      if (!(id in MODULE_DOC_IDS)) {
        missing.push(`${id} (unmapped)`);
        continue;
      }
      const target = MODULE_DOC_IDS[id];
      if (target !== null && !docExists(target)) {
        missing.push(`${id} -> ${target} (file missing)`);
      }
    }
    expect(missing).toEqual([]);
  });

  it('points every page override at an existing doc file', () => {
    const broken = Object.entries(PAGE_DOC_IDS).filter(([, docId]) => !docExists(docId));
    expect(broken).toEqual([]);
  });

  it('builds reader URLs with page overrides taking precedence', () => {
    expect(moduleDocsHref('docs')).toBeNull();
    expect(moduleDocsHref(undefined)).toBeNull();
    expect(moduleDocsHref('finance')).toBe('/erp/docs/read/linear-erp/backend/modules/finance');
    expect(moduleDocsHref('access', '/erp/access/webhooks')).toBe(
      '/erp/docs/read/linear-erp/backend/modules/webhooks',
    );
    expect(moduleDocsHref('access', '/erp/access/unknown-page')).toBe(
      '/erp/docs/read/linear-erp/backend/modules/auth',
    );
    expect(moduleDocsHref('unregistered-custom-module')).toBe('/erp/docs');
  });
});
