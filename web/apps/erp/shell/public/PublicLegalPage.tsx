import { useEffect } from 'react';
import { useParams } from 'react-router-dom';
import { ShieldCheckIcon } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { DocumentReader } from '@linearbits/design/ui/DocumentReader';
import { ERP_PATHS } from '@erp/erpPaths';
import { SECURITY_COMPLIANCE_CARDS, getLegalDocument } from './data/legal';
import { PublicSiteFrame } from './PublicSiteFrame';

export function PublicLegalPage() {
  const { slug = 'privacy' } = useParams();
  const doc = getLegalDocument(slug);
  useEffect(() => {
    const previous = document.title;
    document.title = doc
      ? `${doc.title} · Linear ERP · LinearBits`
      : 'Legal document not found · Linear ERP · LinearBits';
    return () => {
      document.title = previous;
    };
  }, [doc]);

  if (!doc) {
    return (
      <PublicSiteFrame
        level={3}
        crumbs={[
          { label: 'LinearBits', href: '/company' },
          { label: 'Linear ERP', href: ERP_PATHS.publicSite },
          { label: 'Legal' },
        ]}
      >
        <div className="mx-auto max-w-3xl px-4 py-16">
          <EmptyState title="Legal document not found" />
        </div>
      </PublicSiteFrame>
    );
  }

  return (
    <PublicSiteFrame
      level={3}
      crumbs={[
        { label: 'LinearBits', href: '/company' },
        { label: 'Linear ERP', href: ERP_PATHS.publicSite },
        { label: doc.title },
      ]}
    >
      <div className="min-w-0 px-4 pt-6 [--document-header:calc(3.25rem+1px+env(safe-area-inset-top))] sm:px-6 sm:pt-8">
        <DocumentReader
          key={doc.slug}
          title={doc.title}
          metadata={
            <>
              <ShieldCheckIcon aria-hidden="true" className="size-4 text-accent" />
              Updated {doc.lastUpdated}
            </>
          }
          introduction={
            doc.slug === 'security' && (
              <div className="grid gap-3 sm:grid-cols-3">
                {SECURITY_COMPLIANCE_CARDS.map((card) => (
                  <div
                    key={card.title}
                    className="rounded-[var(--radius)] border border-edge bg-panel p-4"
                  >
                    <h2 className="text-sm font-semibold text-ink">{card.title}</h2>
                    <p className={cn(chromeText.xs, 'mt-1 text-ink2')}>{card.description}</p>
                  </div>
                ))}
              </div>
            )
          }
          sections={doc.sections.map((sec) => ({
            id: sec.id,
            title: sec.title,
            content: sec.paragraphs.map((paragraph, index) => <p key={index}>{paragraph}</p>),
          }))}
        />
      </div>
    </PublicSiteFrame>
  );
}
