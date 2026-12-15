import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useSettingsNavigationGuard } from '@erp/hooks/useErpConfiguration';

export function useSettingsDraftGuard(dirty: boolean) {
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The changes to these settings have not been saved.',
  });
  useSettingsNavigationGuard(dirty ? guard : undefined);
  return prompt;
}
