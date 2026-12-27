import type { ReactNode } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useAutomationAccess } from '@erp/components/automationAccess';
import {
  MODULE_AUTOMATION_ID,
  MODULE_AUTOMATION_TITLE,
  ModuleAutomationPanel,
} from '@erp/components/ModuleAutomationPanel';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { SettingsLinkList, type SettingsLink } from './SettingsParts';

interface SectionLink {
  readonly id: string;
  readonly label: string;
}

export function SettingsSectionNav({ sections }: { readonly sections: readonly SectionLink[] }) {
  return (
    <nav aria-label="On this page" className="border-b border-edge pb-3">
      <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
        {sections.map(({ id, label }) => (
          <li key={id}>
            <a
              href={`#${id}`}
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex min-h-8 items-center rounded-[var(--radius)] border border-edge bg-panel px-2.5 font-medium text-ink2 hover:bg-panel2 hover:text-ink',
              )}
            >
              {label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}

export function SettingsGroup({
  id,
  title,
  description,
  children,
}: {
  readonly id: string;
  readonly title: string;
  readonly description?: string;
  readonly children: ReactNode;
}) {
  return (
    <section id={id} tabIndex={-1} aria-labelledby={`${id}-title`} className="scroll-mt-6">
      <ErpStack tight>
        <header className="space-y-1">
          <h2 id={`${id}-title`} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
            {title}
          </h2>
          {description && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{description}</p>}
        </header>
        {children}
      </ErpStack>
    </section>
  );
}

const RECORDS = { id: 'related-records', label: 'Related records' } as const;
const AUTOMATION = { id: MODULE_AUTOMATION_ID, label: MODULE_AUTOMATION_TITLE } as const;

export function BusinessSettingsLayout({
  moduleId,
  sections,
  links,
  children,
}: {
  /** The app these are the settings of. */
  readonly moduleId: string;
  readonly sections: readonly SectionLink[];
  readonly links: readonly SettingsLink[];
  readonly children: ReactNode;
}) {
  const { canOpen } = useErpConfiguration();
  const visibleLinks = canOpen ? links.filter((link) => canOpen(link.to)) : links;
  const automated = useAutomationAccess().any;
  return (
    <ErpStack>
      <SettingsSectionNav
        sections={[
          ...sections,
          ...(automated ? [AUTOMATION] : []),
          ...(visibleLinks.length > 0 ? [RECORDS] : []),
        ]}
      />
      {children}
      <ModuleAutomationPanel moduleId={moduleId} />
      {visibleLinks.length > 0 && (
        <ErpSection title={RECORDS.label} domId={RECORDS.id} className="scroll-mt-6">
          <SettingsLinkList label="Configuration records" links={visibleLinks} />
        </ErpSection>
      )}
    </ErpStack>
  );
}
