import { useEffect } from 'react';
import { useParams } from 'react-router-dom';
import { ShieldCheck } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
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
      <PublicSiteFrame>
        <div className="mx-auto max-w-3xl px-4 py-16">
          <EmptyState title="Legal document not found" />
        </div>
      </PublicSiteFrame>
    );
  }

  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-4xl space-y-8 px-4 py-12 sm:px-6">
        <div>
          <Chip icon={<ShieldCheck className="size-3" />}>Updated {doc.lastUpdated}</Chip>
          <h1 className="mt-3 text-3xl font-bold text-ink">{doc.title}</h1>
        </div>

        {doc.slug === 'security' && (
          <div className="grid gap-4 sm:grid-cols-3">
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
        )}

        <div className="space-y-6">
          {doc.sections.map((sec) => (
            <section key={sec.id} className="space-y-2">
              <h2 className="text-lg font-semibold text-ink">{sec.title}</h2>
              {sec.paragraphs.map((p, idx) => (
                <p key={idx} className="text-sm leading-relaxed text-ink2">
                  {p}
                </p>
              ))}
            </section>
          ))}
        </div>
      </div>
    </PublicSiteFrame>
  );
}
