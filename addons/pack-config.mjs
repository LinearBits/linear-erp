import { readFileSync, writeFileSync } from 'node:fs';

const { extends: base, compilerOptions, ...project } = JSON.parse(readFileSync('tsconfig.json', 'utf8'));
const shared = JSON.parse(readFileSync(base, 'utf8'));
const config = { ...project, compilerOptions: { ...shared.compilerOptions, ...compilerOptions } };
writeFileSync('dist/tsconfig.source.json', `${JSON.stringify(config, null, 2)}\n`);
