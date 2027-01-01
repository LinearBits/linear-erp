import type { ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { TillCommandDialog, type ColleagueTill } from './TillCommandDialog';

export type { ColleagueTill } from './TillCommandDialog';

/**
 * Sell before a till is chosen: floats the centered `TillCommandDialog` over
 * the workspace instead of rendering a sparse standalone `PickList` page, while
 * keeping `:root[data-pos-register]` inactive until an open till is entered.
 */
export function TillStart({
  colleague = null,
  gone,
  paired,
  terminalRegisterId,
  onPick,
  children,
}: {
  readonly colleague?: ColleagueTill | null;
  readonly gone: boolean;
  readonly paired: boolean;
  readonly terminalRegisterId?: string | undefined;
  readonly onPick: (session: ErpRecord) => void;
  readonly children: ReactNode;
}) {
  const navigate = useNavigate();

  return (
    <div data-erp-hue="emerald" className="min-h-64 flex-1">
      <TillCommandDialog
        open
        colleague={colleague}
        gone={gone}
        paired={paired}
        terminalRegisterId={terminalRegisterId}
        onPick={onPick}
        onClose={paired ? undefined : () => void navigate(erpModulePath('pos', 'tills'))}
      >
        {children}
      </TillCommandDialog>
    </div>
  );
}
