import { BookOpen, LibraryBig, Search } from 'lucide-react';
import { defineModule } from '@linearbits/sdk';

/**
 * The Linear ERP documentation (formerly part of the linear-docs Docusaurus
 * app): the docs library, a reader with sidebar, contents and previous/next,
 * and full-text search. Content ships with the module (`content/`) and loads
 * on demand; no ERP backend module is needed. The platform's own guides live
 * in each repository's `docs/` folder.
 */
export default defineModule({
  id: 'docs',
  suite: 'kernel',
  title: 'Docs library',
  description: 'Linear ERP documentation: its architecture and every backend module.',
  icon: LibraryBig,
  category: 'Workspace',
  order: 90,
  scope: 'both',
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'Docs library',
      icon: LibraryBig,
      load: () => import('./pages/DocsHomePage'),
    },
    {
      path: 'read/*',
      title: 'Doc',
      icon: BookOpen,
      nav: false,
      load: () => import('./pages/DocReaderPage'),
    },
    {
      path: 'search',
      title: 'Search docs',
      icon: Search,
      load: () => import('./pages/DocsSearchPage'),
    },
  ],
});
