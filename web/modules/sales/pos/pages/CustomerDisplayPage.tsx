import { useState } from 'react';
import { MonitorSmartphoneIcon } from 'lucide-react';
import { Navigate, useHref } from 'react-router-dom';
import { Notice } from '@linearbits/sdk/ui';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { SearchField } from '@erp/components/HubParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack } from '@erp/components/PageKit';
import { PickList } from '../components/PickList';
import { displayChannelsSupported } from '../lib/useDisplayChannel';
import { useRegisters } from '../lib/usePos';

/**
 * `/erp/pos/customer-display`: opens the shopper's screen (`CustomerScreenPage`)
 * for a register in a window of its own, to drag onto the display facing them.
 */
export default function CustomerDisplayPage() {
  const can = useErpCan();
  const [registerId] = useQueryParam('register', '');
  const registers = useRegisters();
  const [blocked, setBlocked] = useState('');
  const [query, setQuery] = useQueryText('q');
  const screen = useHref(ERP_PATHS.posCustomerScreen);
  const rows = registers.data?.items ?? [];
  const term = query.trim().toLowerCase();
  const matches = rows.filter((register) =>
    [register['name'], register['register_number']].some((value) =>
      String(value ?? '')
        .toLowerCase()
        .includes(term),
    ),
  );

  if (registerId) {
    return (
      <Navigate
        to={`${ERP_PATHS.posCustomerScreen}?register=${encodeURIComponent(registerId)}`}
        replace
      />
    );
  }

  const openFor = (id: string) => {
    const opened = window.open(
      `${screen}?register=${encodeURIComponent(id)}`,
      `customer-display-${id}`,
      'popup,width=1024,height=768',
    );
    setBlocked(opened === null ? id : '');
  };

  return (
    <ErpPage
      size="default"
      icon={MonitorSmartphoneIcon}
      eyebrow="Point of sale"
      title="Customer display"
      description="Opens the shopper's screen in its own window. It follows the till on that register in this browser, so open it on the computer the till runs on."
    >
      <ErpStack>
        {!displayChannelsSupported() && (
          <Notice
            badge="Unsupported"
            badgeTone="warning"
            title="This browser cannot follow the till"
            description="Open the display in a current Chrome, Edge, Firefox, or Safari."
          />
        )}
        {blocked && (
          <Notice
            badge="Blocked"
            badgeTone="warning"
            title="The browser blocked the new window"
            description="Allow pop-ups for this site, then choose the register again."
            actions={
              <ButtonLink
                to={`${ERP_PATHS.posCustomerScreen}?register=${encodeURIComponent(blocked)}`}
              >
                Open in this tab
              </ButtonLink>
            }
          />
        )}
        <PickList
          id="pick-register"
          title="Which register does the shopper face?"
          what="the registers"
          actions={
            rows.length > 1 && (
              <SearchField
                label="Search registers"
                placeholder="Name or register number"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                slashFocus
                className="w-52 max-w-full"
              />
            )
          }
          options={matches.map((register) => ({
            id: String(register.id ?? ''),
            label: String(register['name'] ?? register['register_number'] ?? 'Register'),
          }))}
          loading={registers.loading}
          error={registers.error}
          onRetry={registers.reload}
          onPick={openFor}
          empty={
            term && rows.length
              ? {
                  icon: <MonitorSmartphoneIcon />,
                  title: 'No matching registers',
                  hint: 'Check the register name or number.',
                }
              : {
                  icon: <MonitorSmartphoneIcon />,
                  title: 'No active registers',
                  hint: 'A display follows the till ringing up on one register.',
                  action: can('registers:create') ? (
                    <ButtonLink to={erpModulePath('pos', 'registers')} size="xs" variant="primary">
                      Add a register
                    </ButtonLink>
                  ) : undefined,
                }
          }
        />
      </ErpStack>
    </ErpPage>
  );
}
