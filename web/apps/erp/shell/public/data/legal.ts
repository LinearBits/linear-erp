import { findBySlug } from './slugUtils';

export interface LegalComplianceCard {
  title: string;
  description: string;
}

export const SECURITY_COMPLIANCE_CARDS: LegalComplianceCard[] = [
  {
    title: 'Encryption at rest',
    description: 'Tenant data encrypted in PostgreSQL storage layers.',
  },
  { title: 'Row-level security', description: 'Database RLS isolates tenant and company scopes.' },
  { title: 'Audit logging', description: 'Operational actions recorded for compliance review.' },
];

interface LegalSection {
  id: string;
  title: string;
  paragraphs: string[];
}

export interface LegalDocument {
  slug: string;
  pageName: string;
  title: string;
  lastUpdated: string;
  sections: LegalSection[];
}

const LEGAL_DOCUMENTS: LegalDocument[] = [
  {
    slug: 'privacy',
    pageName: 'PublicPrivacy',
    title: 'Privacy Policy',
    lastUpdated: '2026-01-01',
    sections: [
      {
        id: 'overview',
        title: 'Overview',
        paragraphs: [
          'Linear ERP ("we", "our") processes business data you enter into the platform on behalf of your organization.',
          'This policy describes what we collect, why we use it, and the choices available to workspace administrators.',
        ],
      },
      {
        id: 'data-we-collect',
        title: 'Data we collect',
        paragraphs: [
          'Account information such as name, email, and organization details when you register or are invited.',
          'Operational data you create in the ERP — products, orders, inventory movements, financial records, and audit logs.',
          'Technical logs including IP address, device type, and application errors to maintain security and reliability.',
        ],
      },
      {
        id: 'your-rights',
        title: 'Your rights',
        paragraphs: [
          'Workspace administrators may export or delete tenant data subject to contractual and legal retention requirements.',
          'Contact your organization administrator or LinearBits support for access, correction, or deletion requests.',
        ],
      },
    ],
  },
  {
    slug: 'terms',
    pageName: 'PublicTerms',
    title: 'Terms of Service',
    lastUpdated: '2026-01-01',
    sections: [
      {
        id: 'acceptance',
        title: 'Acceptance',
        paragraphs: [
          'By accessing Linear ERP you agree to these terms on behalf of yourself and your organization.',
          'If you do not agree, do not use the service.',
        ],
      },
      {
        id: 'use-of-service',
        title: 'Use of the service',
        paragraphs: [
          'You are responsible for accounts created under your workspace and for compliance with applicable laws.',
          'You may not attempt to bypass security controls, probe systems without authorization, or resell access without agreement.',
        ],
      },
      {
        id: 'availability',
        title: 'Availability',
        paragraphs: [
          'We strive for high availability but do not guarantee uninterrupted service. Planned maintenance will be communicated when possible.',
        ],
      },
    ],
  },
  {
    slug: 'security',
    pageName: 'PublicSecurity',
    title: 'Security',
    lastUpdated: '2026-01-01',
    sections: [
      {
        id: 'architecture',
        title: 'Architecture',
        paragraphs: [
          'Tenant data is isolated using row-level security policies enforced at the database layer.',
          'Authentication uses industry-standard token-based sessions with configurable expiry.',
        ],
      },
      {
        id: 'access-control',
        title: 'Access control',
        paragraphs: [
          'Role-based permissions gate module and action access within each workspace.',
          'Administrators can audit user activity through system logs where enabled.',
        ],
      },
      {
        id: 'reporting',
        title: 'Reporting issues',
        paragraphs: [
          'If you discover a security concern, contact your Linear ERP administrator or support channel promptly.',
          'We investigate good-faith reports and work to remediate verified issues.',
        ],
      },
    ],
  },
  {
    slug: 'cookies',
    pageName: 'PublicCookiePolicy',
    title: 'Cookie Policy',
    lastUpdated: '2026-01-01',
    sections: [
      {
        id: 'what-are-cookies',
        title: 'What are cookies',
        paragraphs: [
          'Cookies are small text files placed on your device when you visit a website. They help the site remember your preferences and enable certain functionality.',
          'We use first-party cookies only — no third-party advertising trackers are set by LinearBits.',
        ],
      },
      {
        id: 'cookies-we-use',
        title: 'Cookies we use',
        paragraphs: [
          'Authentication cookies: used to keep you signed in during a session. These are strictly necessary and cannot be disabled.',
          'Preference cookies: store your theme (light/dark/system) and consent decision. These persist across sessions.',
        ],
      },
      {
        id: 'managing-cookies',
        title: 'Managing cookies',
        paragraphs: [
          'You can delete cookies at any time using your browser settings. Clearing authentication cookies will sign you out.',
          'Linear ERP sets no analytics or advertising cookies, so there is nothing to opt out of beyond the cookies the site needs to work.',
        ],
      },
      {
        id: 'contact',
        title: 'Contact',
        paragraphs: ['For questions about cookie usage, contact support@linearbits.com.'],
      },
    ],
  },
];

export function getLegalDocument(slug: string): LegalDocument | undefined {
  return findBySlug(LEGAL_DOCUMENTS, slug);
}
