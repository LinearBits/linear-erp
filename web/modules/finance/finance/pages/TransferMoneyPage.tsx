import { useMemo } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeftRightIcon } from 'lucide-react';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { financePath, reconciliationReturnPath } from '../lib/links';
import { companyDay } from '../lib/periods';
import type { TransferDraft } from '../lib/transferForm';
import { TransferForm } from '../components/TransferForm';

/**
 * Records money moved between two of the company's own accounts.
 * `?from=&to=&amount=&date=&reference=` (from an unmatched bank statement
 * line) fills the form in, and `reconcile` returns there afterwards.
 */
export default function TransferMoneyPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const today = companyDay(useErpCompany()?.timezone);
  const currency = useErpCurrency() ?? '';
  const initial = useMemo<TransferDraft>(() => {
    const amount = params.get('amount')?.trim() ?? '';
    return {
      from: params.get('from') ?? '',
      to: params.get('to') ?? '',
      amount: /^\d+(?:\.\d+)?$/.test(amount) && Number(amount) > 0 ? amount : '',
      received: '',
      fee: '',
      date: params.get('date') || today,
      reference: params.get('reference') ?? '',
      notes: '',
    };
  }, [params, today]);
  const back = reconciliationReturnPath(params) ?? financePath('transfers');

  return (
    <ErpPage
      size="default"
      icon={ArrowLeftRightIcon}
      eyebrow="Finance"
      title="Transfer money"
      description="Move money between your own accounts: cash taken to the bank, one bank to another, or a company card paid off."
    >
      <ErpPanel className="max-w-3xl">
        <TransferForm
          key={params.toString()}
          initial={initial}
          currency={currency}
          today={today}
          onCancel={() => void navigate(back)}
          onSaved={() => void navigate(back)}
        />
      </ErpPanel>
    </ErpPage>
  );
}
