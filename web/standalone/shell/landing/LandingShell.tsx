import { useLocation } from 'react-router-dom';
import { LandingLink, LandingShellFrame } from '@linearbits/shell-kit/landing/LandingShell';
import { ProductLandingHeader } from '@linearbits/shell-kit/landing/ProductLandingHeader';
import { handleLandingLinkClick, landingHref } from '@linearbits/shell-kit/landing/landingNav';

export {
  LandingFeedbackBadge,
  LandingLink,
  LandingSectionHeader,
  type LandingPillar,
} from '@linearbits/shell-kit/landing/LandingShell';

const sections = [
  { label: 'Overview', href: '/erp/site' },
  { label: 'Modules', href: '/erp/product' },
  { label: 'Solutions', href: '/erp/solutions/retail', section: '/erp/solutions/' },
  { label: 'Pricing', href: '/erp/pricing' },
];

export function LandingShell(props: Parameters<typeof LandingShellFrame>[0]) {
  const { pathname } = useLocation();
  const { onNavigate } = props;
  const header = (
    <ProductLandingHeader
      mode="erp"
      onNavigate={onNavigate}
      navigation={sections.map((item) => {
        const active = item.section ? pathname.startsWith(item.section) : pathname === item.href;
        const href = landingHref(item.href);
        return (
          <a
            key={item.href}
            className="lb-header__pill"
            aria-current={active ? 'page' : undefined}
            href={href}
            onClick={(event) => handleLandingLinkClick(href, event, onNavigate)}
          >
            {item.label}
          </a>
        );
      })}
    >
      <LandingLink
        href="/erp/workspaces"
        className="lb-btn lb-btn--primary lb-btn--sm"
        onNavigate={onNavigate}
      >
        Workspaces
      </LandingLink>
    </ProductLandingHeader>
  );
  return <LandingShellFrame {...props} header={props.header ?? header} />;
}
