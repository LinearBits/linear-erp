import { AgingReportView } from '../components/AgingReportView';

/** Receivables aging report: customer balances by days past due on a day. */
export default function ArAgingPage() {
  return <AgingReportView side="receivable" />;
}
