import { writeFileSync } from 'node:fs';
import { locale } from '../dist/index.js';

writeFileSync(new URL('../dist/locale.json', import.meta.url), `${JSON.stringify(locale, null, 2)}\n`);
