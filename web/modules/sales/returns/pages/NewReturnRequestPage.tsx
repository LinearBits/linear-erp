import { useNavigate } from 'react-router-dom';
import { PackageXIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { NewRmaDialog } from '../components/NewRmaDialog';

/**
 * `/erp/returns/new?invoice=<id>|sale=<id>`: deep-link route that opens the
 * centered `NewRmaDialog` immediately over the Returns workspace.
 */
export default function NewReturnRequestPage() {
  const navigate = useNavigate();
  const [invoice, setInvoice] = useQueryParam('invoice', '');
  const [sale, setSale] = useQueryParam('sale', '');
  const back = () => void navigate(erpModulePath('returns', 'rma-requests'));

  return (
    <ErpPage
      size="default"
      icon={PackageXIcon}
      eyebrow="Returns"
      title="New RMA request"
      description="Create a return authorization from an invoice or till sale."
      actions={
        <ButtonLink to={`${erpModulePath('returns', 'rma-requests')}?new=1`} variant="quiet">
          Write one without a sale
        </ButtonLink>
      }
    >
      <NewRmaDialog
        open
        initialInvoice={invoice}
        initialSale={sale}
        onSourceChange={(next) => {
          setInvoice(next.kind === 'invoice' ? next.id : '');
          setSale(next.kind === 'sale' ? next.id : '');
        }}
        onClose={back}
      />
    </ErpPage>
  );
}
