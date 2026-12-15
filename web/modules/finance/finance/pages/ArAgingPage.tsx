import { AgingReportView } from '../ui/AgingReportView';

/** Receivables aging report: customer balances by days past due on a day. */
export default function ArAgingPage() {
  return <AgingReportView side="receivable" />;
}
