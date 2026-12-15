import { registerRbacAliases } from '@linearbits/sdk';
import { GENERATED_ACTION_ALIASES } from '@linearbits/erp-shared/shared/rbac/actionAliases.generated';
import { GENERATED_RESOURCE_ALIASES } from '@linearbits/erp-shared/apps/tenants/src/domains/auth/runtime/resources.generated';

/**
 * The ERP's RBAC aliases (`employees` → `employee`, …), registered when this
 * module loads. Every ERP permission check imports it, so the shell entries
 * LinearBits mounts outside `/erp` (home, rail, launcher) resolve plural
 * permissions on a cold load too.
 */
registerRbacAliases({
  resources: GENERATED_RESOURCE_ALIASES,
  actions: GENERATED_ACTION_ALIASES,
});
