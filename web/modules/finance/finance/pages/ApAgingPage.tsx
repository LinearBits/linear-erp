import { AgingReportView } from '../components/AgingReportView';

/** Payables aging report: supplier balances by days past due on a day. */
export default function ApAgingPage() {
  return <AgingReportView side="payable" />;
}
