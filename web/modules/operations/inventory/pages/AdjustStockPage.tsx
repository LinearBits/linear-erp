import { useNavigate, useSearchParams } from 'react-router-dom';
import { SlidersHorizontalIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { AdjustStockSheet, type AdjustStockSheetProps } from './AdjustStockSheet';

export { AdjustStockSheet, type AdjustStockSheetProps };

/**
 * `/erp/inventory/adjust`: opens `AdjustStockSheet` directly over the Inventory
 * context so bookmarked links and `?product=&variant=&warehouse=&type=` work as a
 * slide-over dialog instead of a sparse full-page form.
 */
export default function AdjustStockPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const back = () => void navigate(erpModulePath('inventory', 'adjustments'));
  return (
    <ErpPage
      size="default"
      icon={SlidersHorizontalIcon}
      eyebrow="Inventory"
      title="Adjust stock"
      description="Add stock or write it off by hand. Physical recounts go through stock counts instead."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'inventory.adjustment_policy',
              title: 'Stock adjustment policy',
            }}
          >
            Adjustment policy flow
          </LogicFlowButton>
          <RecordAutomationBar entity="StockAdjustment" />
        </>
      }
    >
      <AdjustStockSheet
        open
        initialProduct={params.get('product') ?? ''}
        initialVariant={params.get('variant') ?? ''}
        initialWarehouse={params.get('warehouse') ?? ''}
        initialType={params.get('type') ?? undefined}
        onClose={back}
        onSaved={back}
      />
    </ErpPage>
  );
}
