import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { ERP_ALL_MODULES } from './moduleRegistry';

const MODULES = fileURLToPath(new URL('../../../modules/', import.meta.url));

/** Each app's folder with its manifest. */
const manifests = readdirSync(MODULES, { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .flatMap((group) =>
    readdirSync(join(MODULES, group.name))
      .map((app) => join(MODULES, group.name, app))
      .filter((folder) => existsSync(join(folder, 'module.ts')))
      .map((folder) => ({ folder, source: readFileSync(join(folder, 'module.ts'), 'utf8') })),
  );

function pageFile(moduleId: string, path: string): string {
  const app = manifests.find(({ source }) => source.includes(`\n  id: '${moduleId}'`));
  const entry = app?.source.split(`path: '${path}'`)[1]?.split("path: '")[0];
  const file = /import\('([^']+)'\)/.exec(entry ?? '')?.[1];
  return app && file ? resolve(app.folder, `${file}.tsx`) : '';
}

/** Whether a page draws the bar itself or through a part of its own app. */
function drawsBar(file: string, seen = new Set<string>()): boolean {
  if (seen.has(file) || !existsSync(file)) return false;
  seen.add(file);
  const source = readFileSync(file, 'utf8');
  if (source.includes('<RecordAutomationBar')) return true;
  return [...source.matchAll(/(?:from|import\() ?'(\.{1,2}\/[^']+)'/g)].some(([, part]) =>
    drawsBar(resolve(dirname(file), `${part}.tsx`), seen),
  );
}

/** The records of the automation apps are the rules and workflows themselves. */
const recordPages = ERP_ALL_MODULES.filter((module) => module.category !== 'Automation').flatMap(
  (module) =>
    (module.entities ?? []).flatMap((surface) =>
      surface.recordPage ? [[module.id, surface.recordPage, surface.entity] as const] : [],
    ),
);

describe('pages that open one record', () => {
  it('are the ones the lists lead to', () => {
    expect(recordPages.length).toBeGreaterThan(20);
  });

  it.each(recordPages)('%s/%s shows what acts on a %s', (moduleId, path) => {
    const file = pageFile(moduleId, path);
    expect(file, 'its page in module.ts').not.toBe('');
    expect(drawsBar(file), `<RecordAutomationBar> in ${file}`).toBe(true);
  });
});
