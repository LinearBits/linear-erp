import { FingerprintIcon } from 'lucide-react';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { erpModulePath } from '@erp/erpPaths';
import { UuidGuide } from '../uuid/UuidGuide';
import { DEV_TOOLS_MODULE_ID, TOOLS } from '../shared/tools';

/** `/erp/dev-tools/uuid/guide`: the UUID reference guide and FAQ. */
export default function UuidGuidePage() {
  const meta = TOOLS.uuidGuide;
  return (
    <ErpPage
      size="default"
      icon={meta.icon}
      title={meta.title}
      description={meta.description}
      actions={
        <ButtonLink
          to={erpModulePath(DEV_TOOLS_MODULE_ID, TOOLS.uuid.path)}
          icon={<FingerprintIcon aria-hidden="true" className="size-3.5" />}
        >
          Open {TOOLS.uuid.title}
        </ButtonLink>
      }
    >
      <UuidGuide />
    </ErpPage>
  );
}
