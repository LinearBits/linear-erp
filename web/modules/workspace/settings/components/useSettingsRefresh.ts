import { useState } from 'react';
import { useSettingsNavigation } from '@erp/hooks/useErpConfiguration';
import { useErpCompanyId } from '@erp/hooks/useErpSession';

export function useSettingsRefresh(reload: () => void) {
  const guard = useSettingsNavigation();
  const companyId = useErpCompanyId();
  const [revision, setRevision] = useState(0);

  return {
    formKey: `${companyId ?? ''}:${revision}`,
    refresh: () =>
      guard(() => {
        setRevision((current) => current + 1);
        reload();
      }),
  };
}
