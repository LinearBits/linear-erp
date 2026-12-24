#!/usr/bin/env node
/**
 * Frontend architecture gate for linear-erp/web:
 *  1. Strict layer DAG inside apps/erp/:
 *     erpPaths -> platform -> kit -> hooks -> components -> shell -> ErpApp
 *     with no direct imports into modules/ (only moduleRegistry.ts glob discovery).
 *  2. Module isolation: modules/<domain>/<id>/ must not import sibling modules,
 *     @erp/shell, or escape the module directory via relative imports.
 *  3. erpPlatform/ isolation: must not import @erp/shell or modules/.
 *  4. Entity definitions stay off Learn and Jobs pages: only the ERP routes
 *     import shell/moduleRegistry.ts; the shared shell reads shell/moduleMenu.ts.
 *  5. Host seams only: `@/` imports stay within @/lib, @/platform, @/design and
 *     @/shell (AGENTS.md); older imports are frozen in hostImportBaseline.json.
 *
 * Zero circular imports, the shrink-only file-size ratchet and the frozen-import
 * ratchet come from `runSuiteArchGate` in @linearbits/arch-tools, loaded through
 * its package export map in the linear-bits checkout beside this repository.
 * `--prune-frozen-imports` drops baseline entries that are no longer used.
 */
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { FILE_SIZE_RATCHET, MAX_PRODUCTION_FILE_LINES } from './fileSizeRatchet.mjs';

const SCRIPTS_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(SCRIPTS_DIR, '..');
const WEB_DIR = path.join(REPO_ROOT, 'web');
const WORKSPACE = path.dirname(REPO_ROOT);
const ARCH_TOOLS = path.join(WORKSPACE, 'linear-bits', 'packages', 'arch-tools');

async function importArchTools(subpath) {
  const manifest = path.join(ARCH_TOOLS, 'package.json');
  if (!fs.existsSync(manifest)) {
    console.error(
      `linear-erp web arch check needs linear-bits checked out beside linear-erp (${ARCH_TOOLS}).`,
    );
    process.exit(1);
  }
  const entry = JSON.parse(fs.readFileSync(manifest, 'utf8')).exports?.[subpath];
  if (!entry) {
    console.error(
      `@linearbits/arch-tools in ${ARCH_TOOLS} has no "${subpath}" export; update linear-bits.`,
    );
    process.exit(1);
  }
  return import(pathToFileURL(path.join(ARCH_TOOLS, entry)).href);
}

const { hostAliasClassifier, runSuiteArchGate } = await importArchTools('./suite-gate');

const APP_LAYER_ORDER = {
  erpPaths: 0,
  platform: 1,
  kit: 2,
  hooks: 3,
  components: 4,
  shell: 5,
  ErpApp: 6,
};

const MODULE_REGISTRY = 'apps/erp/shell/moduleRegistry.ts';
const MODULE_REGISTRY_IMPORTERS = new Set([
  'apps/erp/shell/ErpWorkspaceShell.tsx',
  'apps/erp/shell/ErpRoutes.tsx',
]);

function isProductionFile(rel) {
  if (rel.endsWith('.d.ts')) return false;
  if (/\.(test|spec)\.[jt]sx?$/.test(rel)) return false;
  return !rel.includes('/__tests__/');
}

function appLayerOf(rel) {
  if (rel === 'apps/erp/erpPaths.ts') return 'erpPaths';
  if (rel === 'apps/erp/ErpApp.tsx') return 'ErpApp';
  if (!rel.startsWith('apps/erp/')) return null;
  const part = rel.slice('apps/erp/'.length).split('/')[0];
  return Object.prototype.hasOwnProperty.call(APP_LAYER_ORDER, part) ? part : null;
}

function moduleKeyOf(rel) {
  if (!rel.startsWith('modules/')) return null;
  const parts = rel.split('/');
  return parts.length >= 3 ? `${parts[1]}/${parts[2]}` : null;
}

function checkFile({ rel, imports }) {
  const violations = [];
  const srcAppLayer = appLayerOf(rel);
  const srcModule = moduleKeyOf(rel);

  for (const { spec, target: targetRel } of imports) {
    if (!targetRel || targetRel === rel) continue;

    if (targetRel === MODULE_REGISTRY && !MODULE_REGISTRY_IMPORTERS.has(rel)) {
      violations.push(
        `${rel}: loads every entity definition via ${spec}; read shell/moduleMenu.ts instead`,
      );
    }

    if (srcAppLayer) {
      if (targetRel.startsWith('modules/')) {
        violations.push(`${rel}: apps/erp must not directly import ${spec} (${targetRel})`);
      }
      const dstAppLayer = appLayerOf(targetRel);
      if (dstAppLayer && APP_LAYER_ORDER[srcAppLayer] < APP_LAYER_ORDER[dstAppLayer]) {
        violations.push(
          `${rel}: upward layer import (${srcAppLayer} -> ${dstAppLayer}) via ${spec}`,
        );
      }
    }

    if (rel.startsWith('erpPlatform/')) {
      if (targetRel.startsWith('modules/') || targetRel.startsWith('apps/erp/shell/')) {
        violations.push(`${rel}: erpPlatform must not import ${targetRel} (${spec})`);
      }
    }

    if (srcModule) {
      const dstModule = moduleKeyOf(targetRel);
      if (dstModule && dstModule !== srcModule) {
        violations.push(`${rel}: cross-module import (${srcModule} -> ${dstModule}) via ${spec}`);
      }
      if (targetRel.startsWith('apps/erp/shell/')) {
        violations.push(`${rel}: module must not import @erp/shell (${spec})`);
      }
      if (spec.startsWith('.') && !dstModule) {
        violations.push(`${rel}: relative import escapes module root (${spec})`);
      }
    }
  }
  return violations;
}

function checkAddonsHygiene() {
  const repoRoot = path.dirname(SCRIPTS_DIR);
  const violations = [];
  const addonsDir = path.join(repoRoot, 'addons');
  if (fs.existsSync(addonsDir)) {
    const required = ['LICENSE', 'NOTICE', 'README.md', 'package.json'];
    for (const entry of fs.readdirSync(addonsDir, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue;
      for (const file of required) {
        if (!fs.existsSync(path.join(addonsDir, entry.name, file))) {
          violations.push(`addons/${entry.name}: missing required ${file}`);
        }
      }
    }
  }
  try {
    const tracked = execFileSync('git', ['-C', repoRoot, 'ls-files', '*.DS_Store', '**/.DS_Store'], {
      encoding: 'utf8',
    })
      .trim()
      .split('\n')
      .filter(Boolean);
    for (const file of tracked) {
      violations.push(`${file}: tracked .DS_Store file`);
    }
  } catch {
    // Skip git check outside a git checkout.
  }
  return violations;
}

const addonViolations = checkAddonsHygiene();
if (addonViolations.length > 0) {
  console.error(`linear-erp addons/hygiene check FAILED (${addonViolations.length} violation(s)):`);
  for (const v of addonViolations) console.error(`  [hygiene] ${v}`);
  process.exitCode = 1;
} else {
  process.exitCode = runSuiteArchGate({
  name: 'linear-erp web',
  webDir: WEB_DIR,
  boundaryRoot: WORKSPACE,
  aliases: {
    '@erp/': path.join(WEB_DIR, 'apps/erp'),
    '@erp-platform/': path.join(WEB_DIR, 'erpPlatform'),
  },
  exts: new Set(['.ts', '.tsx', '.js', '.jsx']),
  isProductionFile,
  isSizeExempt: (rel) => rel.endsWith('.generated.ts'),
  checkFile,
  fileSize: { ratchet: FILE_SIZE_RATCHET, maxLines: MAX_PRODUCTION_FILE_LINES },
  serverState: {
    baselineFile: path.join(SCRIPTS_DIR, 'serverStateRatchet.json'),
  },
  smallText: { baselineFile: path.join(SCRIPTS_DIR, 'smallTextRatchet.json') },
  frozenImports: [
    {
      name: 'host-internal',
      classify: hostAliasClassifier({ allow: ['lib', 'platform', 'design', 'shell'] }),
      baselineFile: path.join(SCRIPTS_DIR, 'hostImportBaseline.json'),
      hint: 'Import only the host seams (@/lib, @/platform, @/design, @/shell/<slice>); promote what you need into a seam.',
    },
  ],
});
}
