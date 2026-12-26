import { useMemo, useRef } from 'react';
import { ImageOffIcon, LayoutTemplateIcon } from 'lucide-react';
import type { ProjectDoc, ResolvedLabel } from '../lib/types';
import { useFontsVersion } from '../hooks/useFontsVersion';
import { resolveLabel } from '../lib/labelRender';
import { MM_TO_PX } from '../lib/units';
import { LabelCanvas } from '../components/label/LabelCanvas';
import { useProjectDocCache } from './projectDocs';
import { useElementSize, useInView } from '../hooks/useInView';
import type { JSX } from 'react';

interface ProjectThumbnailProps {
  projectId: string;
  /** Changes whenever the stored project does; keys the doc cache. */
  stamp: string;
  designCount: number;
  /** The open project, read from the store instead of storage. */
  liveDoc?: ProjectDoc | null | undefined;
}

const PADDING_PX = 18;
const MAX_SCALE = 1.6;

type Preview =
  | { kind: 'empty' }
  | { kind: 'error' }
  | { kind: 'label'; resolved: ResolvedLabel; rtl: boolean };

function previewFor(doc: ProjectDoc | null): Preview {
  const first = doc?.nodes[0];
  if (!doc || !first) return { kind: 'empty' };
  try {
    const productId = first.data.productId;
    const product = productId ? (doc.products[productId] ?? null) : null;
    const resolved = resolveLabel(first.data, product, {
      settings: doc.settings,
      preview: product === null,
    });
    const rtl = resolved.primitives.some((primitive) => primitive.kind === 'text' && primitive.rtl);
    return { kind: 'label', resolved, rtl };
  } catch {
    return { kind: 'error' };
  }
}

export function ProjectThumbnail({
  projectId,
  stamp,
  designCount,
  liveDoc,
}: ProjectThumbnailProps) {
  const [viewRef, inView] = useInView<HTMLDivElement>();
  const frameRef = useRef<HTMLDivElement>(null);
  const box = useElementSize(frameRef);

  const projectDocCache = useProjectDocCache();
  const fontsVersion = useFontsVersion();

  const preview = useMemo<Preview | null>(() => {
    void fontsVersion;
    if (!inView) return null;
    const doc =
      liveDoc !== undefined && liveDoc !== null ? liveDoc : projectDocCache.get(projectId, stamp);
    return previewFor(doc);
  }, [projectDocCache, inView, liveDoc, projectId, stamp, fontsVersion]);

  let art: JSX.Element | null = null;
  if (preview?.kind === 'label' && box.width > 0 && box.height > 0) {
    const { resolved } = preview;
    const natW = resolved.widthMm * MM_TO_PX;
    const natH = resolved.heightMm * MM_TO_PX;
    const scale = Math.max(
      0.01,
      Math.min(
        (box.width - PADDING_PX * 2) / natW,
        (box.height - PADDING_PX * 2) / natH,
        MAX_SCALE,
      ),
    );
    const width = natW * scale;
    const height = natH * scale;
    art = (
      <div className="dash-thumb__stage" style={{ width, height }}>
        {designCount > 1 ? <span className="dash-thumb__sheet" aria-hidden="true" /> : null}
        <div className="dash-thumb__art" dir={preview.rtl ? 'rtl' : undefined}>
          <LabelCanvas resolved={resolved} scale={scale} showImagePlaceholders={false} />
        </div>
      </div>
    );
  }

  return (
    <div ref={viewRef} className="dash-thumb" aria-hidden="true">
      <div ref={frameRef} className="dash-thumb__frame">
        {preview === null ? <span className="dash-thumb__skeleton" /> : null}
        {preview?.kind === 'empty' ? (
          <span className="dash-thumb__empty">
            <LayoutTemplateIcon size={18} strokeWidth={1.75} />
            <span>No designs yet</span>
          </span>
        ) : null}
        {preview?.kind === 'error' ? (
          <span className="dash-thumb__empty">
            <ImageOffIcon size={18} strokeWidth={1.75} />
            <span>Preview unavailable</span>
          </span>
        ) : null}
        {art}
      </div>
    </div>
  );
}
