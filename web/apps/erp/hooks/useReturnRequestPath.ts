import { areBackendCodesEnabled } from '@linearbits/sdk';
import { erpModulePath } from '../erpPaths';
import { useErpBootstrap, useErpCan } from './useErpSession';

/** What the goods were bought on; nothing leaves it to be chosen on the page. */
export interface ReturnRequestSource {
  readonly invoice?: string;
  readonly sale?: string;
}

/** The page that starts a return request. */
export function returnRequestPath({ invoice, sale }: ReturnRequestSource = {}): string {
  const params = new URLSearchParams();
  if (sale) params.set('sale', sale);
  if (invoice) params.set('invoice', invoice);
  const query = params.toString();
  return `${erpModulePath('returns', 'new')}${query ? `?${query}` : ''}`;
}

/** Whether the company handles return requests and the viewer may start one. */
export function useMayAskReturn(): boolean {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  return can('rma_requests:create') && areBackendCodesEnabled(['rma'], enabled);
}
