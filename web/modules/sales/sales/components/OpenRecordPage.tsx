import { Link, useNavigate } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn, Field, focusRing } from '@linearbits/sdk/ui';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { withArticle } from '../lib/format';

/** A record page opened without `?id=`: pick the record to open. */
export function OpenRecordPage({
  icon,
  title,
  description,
  entity,
  noun,
  name,
  placeholder,
  pathFor,
  browse,
}: {
  readonly icon: LucideIcon;
  readonly title: string;
  readonly description: string;
  readonly entity: string;
  /** What is picked, capitalised ("Price list"). */
  readonly noun: string;
  readonly name: string;
  readonly placeholder?: string | undefined;
  readonly pathFor: (id: string) => string;
  readonly browse?: { readonly to: string; readonly label: string } | undefined;
}) {
  const navigate = useNavigate();
  return (
    <ErpPage size="default" icon={icon} eyebrow="Sales" title={title} description={description}>
      <ErpSection
        title={`Open ${withArticle(noun.toLowerCase())}`}
        collapsible={false}
        className="mx-auto w-full max-w-lg"
        bodyClassName="flex flex-col gap-[var(--erp-gap,0.5rem)]"
        padded
        landmark
      >
        <Field label={noun}>
          <RefPicker
            entity={entity}
            name={name}
            label={noun}
            value=""
            onChange={(id) => {
              if (id) void navigate(pathFor(id));
            }}
            placeholder={placeholder}
          />
        </Field>
        {browse && (
          <Link
            to={browse.to}
            className={cn(
              chromeText.xs,
              focusRing,
              'self-start rounded text-[var(--eh-ink)] hover:underline',
            )}
          >
            {browse.label}
          </Link>
        )}
      </ErpSection>
    </ErpPage>
  );
}
