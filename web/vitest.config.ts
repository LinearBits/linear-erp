import path from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

const here = path.dirname(fileURLToPath(import.meta.url));

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.join(here, 'standalone'),
      '@erp': path.join(here, 'apps/erp'),
      '@erp-platform': path.join(here, 'erpPlatform'),
      '@test': path.join(here, 'standalone/test'),
      '@linearbits/erp-shared': path.resolve(here, '../packages/erp-shared'),
      '@linearbits/industry-packs': path.resolve(here, '../addons/industry-packs/src/index.ts'),
      '@linearbits/label-templates': path.resolve(here, '../addons/label-templates/src/index.ts'),
      '@linearbits/locale-egypt': path.resolve(here, '../addons/locale-egypt/src/index.ts'),
      '@linearbits/sdk/addon': path.join(here, 'node_modules/@linearbits/sdk/dist/addon.js'),
    },
  },
  test: {
    environment: 'node',
    globals: false,
    setupFiles: [path.join(here, 'standalone/testSetup.ts')],
    include: [
      'apps/**/*.test.{ts,tsx}',
      'erpPlatform/**/*.test.{ts,tsx}',
      'modules/**/*.test.{ts,tsx}',
      'standalone/**/*.test.{ts,tsx}',
    ],
    exclude: ['node_modules/**', 'dist/**'],
  },
});
