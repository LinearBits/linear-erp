import { useEffect, useRef } from 'react';
import { CheckCircle2 } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { rescueFocus } from '@erp/components/focusRescue';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { CardLink } from './links';

/**
 * What a receiving page shows once goods are in: the receipt, and where to go
 * next. It replaces the form, so the message takes the focus the submit button
 * had, unless the viewer has moved focus elsewhere meanwhile.
 */
export function ReceivedPanel({
  message,
  receiptId,
  againLabel,
  onAgain,
}: {
  readonly message: string;
  readonly receiptId: string | undefined;
  readonly againLabel: string;
  readonly onAgain: () => void;
}) {
  const can = useErpCan();
  const messageRef = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    rescueFocus(messageRef);
  }, []);
  return (
    <ErpSection title="Received" padded collapsible={false}>
      <ErpStack tight>
        <p
          ref={messageRef}
          tabIndex={-1}
          className={cn(chromeText.sm, 'flex items-center gap-2 text-good outline-none')}
        >
          <CheckCircle2 aria-hidden="true" className="size-4" />
          {message}
        </p>
        <div className="flex flex-wrap gap-[var(--erp-gap,0.5rem)]">
          {can('landedcost:create') && receiptId && (
            <CardLink
              to={`${erpModulePath('inventory', 'landed-costs')}?receipt=${encodeURIComponent(receiptId)}`}
            >
              Add freight and duty
            </CardLink>
          )}
          <CardLink to={erpModulePath('inventory', 'receipts')}>Goods receipts</CardLink>
          <Btn variant="quiet" onClick={onAgain}>
            {againLabel}
          </Btn>
        </div>
      </ErpStack>
    </ErpSection>
  );
}
