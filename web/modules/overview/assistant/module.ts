import { FileBarChartIcon, SparklesIcon } from 'lucide-react';
import { defineModule } from '@linearbits/sdk';

/**
 * Assistant (linear-erp `modules/ai`, `POST /api/v1/ai/assistant`): questions
 * about the company's own figures, answered by Claude from the ERP's reports.
 * It reads what the signed-in person may read and changes nothing; each answer
 * lists the reports it was read from. "Reports in words"
 * (`POST /api/v1/ai/report`) turns a description into a table: Claude writes
 * the specification and the ERP's `runReport` function produces the figures.
 */
export default defineModule({
  id: 'assistant',
  suite: 'analytics',
  title: 'Assistant',
  description:
    'Ask about sales, cash, customers, stock and the ledger in plain words; answers come from your reports and say which ones.',
  icon: SparklesIcon,
  category: 'Overview',
  order: 20,
  backendModules: ['ai'],
  pages: [
    {
      path: '',
      title: 'Assistant',
      permission: 'ai:view',
      icon: SparklesIcon,
      load: () => import('./pages/AssistantPage'),
    },
    {
      path: 'report',
      title: 'Reports in words',
      permission: 'ai:view',
      icon: FileBarChartIcon,
      load: () => import('./pages/ReportPage'),
    },
  ],
});
