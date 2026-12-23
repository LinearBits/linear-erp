import {
  AlertTriangleIcon,
  BanIcon,
  Grid3x3Icon,
  HistoryIcon,
  MonitorSmartphoneIcon,
  type LucideIcon,
} from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpGrid, ErpSection } from '@erp/components/PageKit';
import { HubLink } from '@erp/components/HubParts';

interface AuditDoor {
  readonly to: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly hint: string;
  readonly permission: string;
}

const AUDIT = erpModulePath('reports', 'audit-log');

/** The audit trail's views a security review starts from (reports reads `view`, `period`, `q`). */
const DOORS: readonly AuditDoor[] = [
  {
    to: `${AUDIT}?view=serious&period=30d`,
    icon: AlertTriangleIcon,
    title: 'High-severity events',
    hint: 'The last 30 days',
    permission: 'audit_logs:view',
  },
  {
    to: `${AUDIT}?view=failed&period=7d`,
    icon: BanIcon,
    title: 'Refused or failed actions',
    hint: 'The last 7 days',
    permission: 'audit_logs:view',
  },
  {
    to: `${AUDIT}?q=role&period=30d`,
    icon: HistoryIcon,
    title: 'Role changes',
    hint: 'Who gave or took away access',
    permission: 'audit_logs:view',
  },
  {
    to: erpModulePath('access', 'sessions'),
    icon: MonitorSmartphoneIcon,
    title: 'Who is signed in',
    hint: 'Sign out a lost device',
    permission: 'user_sessions:view',
  },
  {
    to: erpModulePath('access', 'matrix'),
    icon: Grid3x3Icon,
    title: 'Permission matrix',
    hint: 'What each role can do',
    permission: 'roles:view',
  },
];

/** Security → audit trail: the doors a security review walks through next. */
export function AuditLinks() {
  const can = useErpCan();
  const doors = DOORS.filter((d) => can(d.permission));
  if (doors.length === 0) return null;
  return (
    <ErpSection
      title="Review activity"
      icon={HistoryIcon}
      description="Where a security review usually starts in the audit trail."
      padded
    >
      <ErpGrid min="15rem">
        {doors.map((door) => (
          <HubLink
            key={door.to}
            to={door.to}
            icon={door.icon}
            title={door.title}
            hint={door.hint}
          />
        ))}
      </ErpGrid>
    </ErpSection>
  );
}
