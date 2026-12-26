import { useNavigate } from 'react-router-dom';
import { CopyIcon, FileCode2Icon, LayoutTemplateIcon } from 'lucide-react';
import { useMemo } from 'react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  SkeletonText,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { loadStandardLayout } from '../lib/requests';

/**
 * `/erp/templates/standard`: the built-in layout (GET /templates/standard),
 * shown as source so a new template can start from it.
 */
export default function StandardLayoutPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const layout = useErpResource('templates:standard', loadStandardLayout);
  const [wrap, setWrap] = useScreenPref<boolean>('wrap', false);
  const content = layout.data ?? '';
  const lines = useMemo(() => (content ? content.split('\n').length : 0), [content]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(content);
      toast.push('Standard layout copied', 'success');
    } catch {
      toast.push('Could not copy. Select the markup and copy it instead.', 'error');
    }
  };

  return (
    <ErpPage
      size="default"
      icon={FileCode2Icon}
      eyebrow="Templates"
      title="Standard layout"
      description="What documents print with when the company has no template of its own. Copy it into a new template to change it."
      actions={
        <>
          <RefreshButton
            loading={layout.loading}
            onClick={layout.reload}
            updatedAt={layout.updatedAt}
          />
          <Btn
            variant="ghost"
            icon={<LayoutTemplateIcon className="size-3.5" />}
            onClick={() => void navigate(erpModulePath('templates', 'documents'))}
          >
            Document templates
          </Btn>
          <Btn
            variant="primary"
            icon={<CopyIcon className="size-3.5" />}
            disabled={!content}
            onClick={() => void copy()}
          >
            Copy markup
          </Btn>
        </>
      }
    >
      <ErpStack>
        {layout.error && !layout.data ? (
          <LoadFailed
            title="Could not load the standard layout"
            error={layout.error}
            onRetry={layout.reload}
          />
        ) : (
          <ErpSection
            title="Handlebars markup"
            description={layout.data ? countOf(lines, 'line') : undefined}
            landmark
            actions={<ErpSwitch label="Wrap long lines" checked={wrap} onChange={setWrap} />}
          >
            {layout.error && (
              <LoadFailedLine
                quiet
                what="the standard layout"
                error={layout.error}
                onRetry={layout.reload}
                className="m-[var(--erp-panel-pad,0.75rem)] mb-0"
              />
            )}
            {layout.loading && !layout.data ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]" aria-busy="true">
                <SkeletonText lines={8} />
              </div>
            ) : !content ? (
              <EmptyState
                icon={<FileCode2Icon />}
                title="The server returned no standard layout."
                action={
                  <Btn variant="ghost" onClick={layout.reload}>
                    Look again
                  </Btn>
                }
              />
            ) : (
              <pre
                role="region"
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'max-h-[70vh] overflow-auto p-[var(--erp-panel-pad,0.75rem)] font-mono text-ink',
                  wrap ? 'break-words whitespace-pre-wrap' : 'whitespace-pre',
                )}
                tabIndex={0}
                aria-label="Standard layout markup"
              >
                {content}
              </pre>
            )}
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
