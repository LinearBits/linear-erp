import { useId, type ReactNode } from 'react';
import { LogInIcon } from 'lucide-react';
import { chromeText } from '@linearbits/shell-kit/chrome/chromeUi';
import { openAuthDialog } from '../../platform/session/authDialogStore';
import { cn } from '../../lib/utils/cn';

type ProductAuthFeature = {
  icon: ReactNode;
  label: string;
};

export function ProductAuthGate({
  variant,
  icon,
  eyebrow,
  title,
  lede,
  features,
  preview,
  previewLabel,
  headingLevel = 'h2',
}: {
  variant: string;
  icon: ReactNode;
  eyebrow: string;
  title: string;
  lede: string;
  features?: ProductAuthFeature[];
  preview?: ReactNode;
  previewLabel?: string;
  headingLevel?: 'h1' | 'h2';
}) {
  const hasFeatures = Boolean(features?.length);
  const hasPreview = preview != null;
  const compact = !hasFeatures && !hasPreview;
  const gateId = useId();
  const Heading = headingLevel;

  return (
    <section
      className={cn(
        `product-auth-gate product-auth-gate--${variant}`,
        compact && 'product-auth-gate--compact',
        'relative isolate flex flex-1 min-h-0 overflow-y-auto',
      )}
      aria-labelledby={`${gateId}-title`}
      aria-describedby={`${gateId}-description`}
    >
      <div className="product-auth-gate__card" data-revealed="true">
        <div className="product-auth-gate__copy">
          <div className="product-auth-gate__icon">{icon}</div>
          <span className="product-auth-gate__eyebrow">{eyebrow}</span>
          <Heading id={`${gateId}-title`}>{title}</Heading>
          <p
            id={`${gateId}-description`}
            className={cn('product-auth-gate__lede', chromeText.base)}
          >
            {lede}
          </p>
          {features && features.length > 0 ? (
            <div className="product-auth-gate__features">
              {features.map((feature) => (
                <div key={feature.label}>
                  {feature.icon}
                  <span>{feature.label}</span>
                </div>
              ))}
            </div>
          ) : null}
          <button
            tabIndex={0}
            type="button"
            onClick={() => openAuthDialog({ tab: 'signup', source: `product-gate:${variant}` })}
            className="product-auth-gate__cta"
          >
            <LogInIcon className="h-4 w-4" />
            Sign in free
          </button>
        </div>
        {hasPreview ? (
          previewLabel ? (
            <aside className="product-auth-gate__preview" aria-label={previewLabel}>
              {preview}
            </aside>
          ) : (
            <div className="product-auth-gate__preview" aria-hidden="true">
              {preview}
            </div>
          )
        ) : null}
      </div>
    </section>
  );
}
