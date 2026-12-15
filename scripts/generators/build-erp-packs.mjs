#!/usr/bin/env node
/**
 * Embeds the ERP's data packs in its Go build from the add-ons in addons/:
 *
 *   addons/locale-egypt    → backend/internal/platform/localepack/egypt.json
 *   addons/industry-packs  → backend/internal/platform/industrypacks/packs.json,
 *                            and the seed profiles' platform/industry_packs.json rows
 *
 * The add-ons' TypeScript sources load through Node's type stripping; their
 * `@linearbits/sdk/addon` import resolves to the SDK source in the linear-bits
 * checkout beside this repository.
 *
 *   node scripts/generators/build-erp-packs.mjs          # write
 *   node scripts/generators/build-erp-packs.mjs --check  # fail on drift
 */
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const erpRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const addonsRoot = join(erpRoot, 'addons');
const sdkAddon = resolve(erpRoot, '../linear-bits-oss/packages/sdk/src/addon.ts');

let hooked = false;

/** Lets Node import an add-on's `src/` the way its NodeNext build resolves it. */
function hookAddonSources() {
  if (hooked) return;
  hooked = true;
  if (!existsSync(sdkAddon)) {
    throw new Error(`build-erp-packs needs linear-bits-oss checked out beside linear-erp-oss (${sdkAddon}).`);
  }
  const addonsUrl = pathToFileURL(addonsRoot).href;
  registerHooks({
    resolve(specifier, context, nextResolve) {
      if (specifier === '@linearbits/sdk/addon') {
        return { url: pathToFileURL(sdkAddon).href, shortCircuit: true };
      }
      if (context.parentURL?.startsWith(addonsUrl) && /^\.\.?\/.*\.js$/.test(specifier)) {
        const url = new URL(specifier.replace(/\.js$/, '.ts'), context.parentURL);
        if (existsSync(fileURLToPath(url))) return { url: url.href, shortCircuit: true };
      }
      return nextResolve(specifier, context);
    },
  });
}

/** An add-on's package name and version, with `pick` of its entry module as plain JSON. */
async function addonData(id, pick) {
  hookAddonSources();
  const dir = join(addonsRoot, id);
  const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'));
  const entry = await import(pathToFileURL(join(dir, 'src/index.ts')).href);
  return { name: pkg.name, version: pkg.version, data: JSON.parse(JSON.stringify(pick(entry))) };
}

const json = (value) => `${JSON.stringify(value, null, 2)}\n`;

export function localeEmbed({ name, version, data }) {
  if (data?.country !== 'EG' || !Array.isArray(data.accounts) || !data.accounts.length) {
    throw new Error(`${name}: locale is not the Egypt pack`);
  }
  return json({ package: name, version, ...data });
}

export function industryPacksEmbed({ name, version, data }) {
  if (data?.version !== version || !Array.isArray(data.packs) || !Array.isArray(data.bundles)) {
    throw new Error(`${name}: catalog is not the ${version} catalog`);
  }
  return json({ package: name, ...data });
}

/** The seed's catalog rows: one per pack, as the ERP's seed files keep them. */
export function industryPackSeedRows({ data }) {
  return json(
    data.packs.map((pack) => ({
      id: pack.id,
      name: pack.name,
      description: pack.description,
      industries: pack.industries,
      required_modules: pack.requiredModules,
      bundle_ids: pack.bundleIds,
      version: data.version,
      status: 'published',
    })),
  );
}

/** Every output this generator writes, repository-relative, with its content. */
export async function buildErpPackFiles() {
  const industry = await addonData('industry-packs', (entry) => entry.catalog);
  const locale = await addonData('locale-egypt', (entry) => entry.locale);
  const seedRows = industryPackSeedRows(industry);
  return {
    'backend/internal/platform/localepack/egypt.json': localeEmbed(locale),
    'backend/internal/platform/industrypacks/packs.json': industryPacksEmbed(industry),
    'backend/db/seed/data/development/platform/industry_packs.json': seedRows,
    'backend/db/seed/data/production/platform/industry_packs.json': seedRows,
  };
}

async function main() {
  const check = process.argv.includes('--check');
  const stale = [];
  const files = await buildErpPackFiles();
  for (const [path, content] of Object.entries(files)) {
    const target = join(erpRoot, path);
    if (existsSync(target) && readFileSync(target, 'utf8') === content) continue;
    if (check) stale.push(relative(erpRoot, target));
    else writeFileSync(target, content);
  }
  if (stale.length) {
    console.error(
      `✗ ERP packs are stale (${stale.join(', ')}); run node scripts/generators/build-erp-packs.mjs`,
    );
    process.exit(1);
  }
  console.log(`✓ ERP packs ${check ? 'match' : 'written for'} ${Object.keys(files).length} files`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  await main();
}
