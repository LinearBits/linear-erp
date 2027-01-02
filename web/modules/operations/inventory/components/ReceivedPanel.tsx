import { useEffect, useRef } from 'react';
import { AlertTriangleIcon, CheckCircle2Icon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { focusLanding, rescueFocus } from '@erp/components/focusRescue';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { CardLink } from './links';

/**
 * What a receiving page shows once goods are in: the receipt, and where to go
 * next. It replaces the form, so the message takes the focus the submit button
 * had, unless the viewer has moved focus elsewhere meanwhile.
 */
export function ReceivedPanel({
  message,
  receiptId,
  billId,
  warnings,
  againLabel,
  onAgain,
}: {
  readonly message: string;
  readonly receiptId: string | undefined;
  readonly billId?: string | undefined;
  readonly warnings?: readonly string[] | undefined;
  readonly againLabel: string;
  readonly onAgain: () => void;
}) {
  const can = useErpCan();
  const messageRef = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (
      !rescueFocus(messageRef) &&
      document.activeElement?.closest('.erp-sheet header') &&
      messageRef.current?.isConnected
    ) {
      focusLanding(messageRef.current);
    }
  }, []);
  return (
    <ErpSection title="Received" padded collapsible={false}>
      <ErpStack tight>
        <p
          ref={messageRef}
          tabIndex={-1}
          className={cn(chromeText.sm, 'flex items-center gap-2 text-good outline-none')}
        >
          <CheckCircle2Icon aria-hidden="true" className="size-4" />
          {message}
        </p>
        {warnings && warnings.length > 0 && (
          <ul
            role="status"
            aria-label="Receiving policy warnings"
            className="flex flex-col gap-1 rounded-[var(--erp-r-sm)] border border-warn/30 bg-warnbg px-3 py-2 text-warn"
          >
            {warnings.map((warning) => (
              <li key={warning} className={cn(chromeText.xs, 'flex items-center gap-1.5')}>
                <AlertTriangleIcon aria-hidden="true" className="size-3.5 shrink-0" />
                <span>{warning}</span>
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-wrap gap-[var(--erp-gap,0.5rem)]">
          {can('landedcost:create') && receiptId && (
            <CardLink
              to={`${erpModulePath('inventory', 'landed-costs')}?receipt=${encodeURIComponent(receiptId)}`}
            >
              Add freight and duty
            </CardLink>
          )}
          {can('goodsreceipt:view') && (
            <CardLink
              to={
                receiptId
                  ? `${erpModulePath('inventory', 'receipts')}?record=${encodeURIComponent(receiptId)}`
                  : erpModulePath('inventory', 'receipts')
              }
            >
              {receiptId ? 'Open receipt' : 'Goods receipts'}
            </CardLink>
          )}
          {billId && can('invoice:view') && (
            <CardLink
              to={`${erpModulePath('finance', 'bills')}?record=${encodeURIComponent(billId)}`}
            >
              Open supplier bill
            </CardLink>
          )}
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'receiving.variance_policy',
              title: 'Receiving variance policy',
            }}
          >
            Variance policy flow
          </LogicFlowButton>
          <CardLink to={ruleStudioPath('receiving.variance_policy')}>Variance policy</CardLink>
          <Btn variant="quiet" onClick={onAgain}>
            {againLabel}
          </Btn>
        </div>
      </ErpStack>
    </ErpSection>
  );
}
