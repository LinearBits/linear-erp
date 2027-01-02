import { readFile } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig, loadEnv, type Connect } from 'vite';
import { VitePWA } from 'vite-plugin-pwa';
import { normalizePwaBase, serviceWorkerScopeForBase } from '@linearbits/shared/pwa/scope';

const here = path.dirname(fileURLToPath(import.meta.url));
const hostPublic = path.resolve(here, '../../linear-bits/web/public');
const imageTypes = {
  svg: 'image/svg+xml',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  png: 'image/png',
  webp: 'image/webp',
};

// The host serves these shared images at the domain root, outside the ERP base path.
const serveHostImage: Connect.NextHandleFunction = (req, res, next) => {
  if (req.method !== 'GET' && req.method !== 'HEAD') return next();
  const file = req.url?.split('?')[0]?.slice(1);
  if (
    !file ||
    !/^(?:assets\/bg-notice-(?:dark|light)\.svg|product-images\/[\w-]+\/v\d+\/[\w-]+\.(?:jpe?g|png|webp))$/.test(
      file,
    )
  )
    return next();
  readFile(path.join(hostPublic, file), (error, data) => {
    if (error) return next();
    const extension = path.extname(file).slice(1) as keyof typeof imageTypes;
    res.setHeader('Content-Type', imageTypes[extension]);
    res.setHeader('Content-Length', data.length);
    res.end(req.method === 'HEAD' ? undefined : data);
  });
};

const base = normalizePwaBase(process.env.VITE_APP_BASE_PATH || '/erp/');
const swScope = serviceWorkerScopeForBase(base);

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, here, '');
  const apiTarget = env.VITE_ERP_API_URL || 'http://127.0.0.1:8081';

  return {
    base,
    define: {
      'import.meta.env.VITE_API_SERVER_URL': JSON.stringify(env.VITE_API_SERVER_URL?.trim() || '/'),
    },
    plugins: [
      react(),
      {
        name: 'erp-host-images',
        configureServer(server) {
          server.middlewares.use(serveHostImage);
        },
        configurePreviewServer(server) {
          server.middlewares.use(serveHostImage);
        },
      },
      VitePWA({
        registerType: 'autoUpdate',
        injectRegister: 'auto',
        scope: swScope,
        manifest: {
          name: 'Linear ERP',
          short_name: 'Linear ERP',
          description: 'Modular business operations, finance, POS, and HR workspace.',
          start_url: base,
          scope: swScope,
          display: 'standalone',
          theme_color: '#131413',
          background_color: '#131413',
        },
        workbox: {
          navigateFallback: `${base}index.html`,
          navigateFallbackAllowlist: [/^\/erp(?:\/|$)/],
          navigateFallbackDenylist: [/^\/api(?:\/|$)/, /^\/ws(?:\/|$)/, /^\/healthz$/],
          globPatterns: ['**/*.{js,css,html,ico,png,svg,woff2}'],
        },
      }),
    ],
    resolve: {
      alias: {
        '@': path.join(here, 'standalone'),
        '@erp': path.join(here, 'apps/erp'),
        '@erp-platform': path.join(here, 'erpPlatform'),
        '@linearbits/erp-shared': path.resolve(here, '../packages/erp-shared'),
        '@linearbits/industry-packs': path.resolve(here, '../addons/industry-packs/src/index.ts'),
        '@linearbits/label-templates': path.resolve(here, '../addons/label-templates/src/index.ts'),
        '@linearbits/locale-egypt': path.resolve(here, '../addons/locale-egypt/src/index.ts'),
        '@linearbits/sdk/addon': path.join(here, 'node_modules/@linearbits/sdk/dist/addon.js'),
      },
    },
    server: {
      port: 5175,
      strictPort: true,
      proxy: {
        '/api': { target: apiTarget, ws: true, changeOrigin: true },
        '/ws': { target: apiTarget, ws: true, changeOrigin: true },
        '/healthz': { target: apiTarget, changeOrigin: true },
      },
    },
    build: {
      outDir: path.join(here, 'dist'),
      emptyOutDir: true,
    },
  };
});
