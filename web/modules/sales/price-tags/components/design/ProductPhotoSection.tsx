import { useEffect, useRef, useState, type DragEvent, type RefObject } from 'react';
import { CheckIcon, ImagePlusIcon, Loader2Icon } from 'lucide-react';
import type { ImportedImage } from '../../lib/imageImport';
import type { LabelNodeShape } from '../../lib/types';
import { importImageFile } from '../../lib/imageImport';
import { createElement } from '../../lib/elementFactory';
import { useProjectStore } from '../../store/projectStore';
import { dragHasFiles, PHOTO_ACCEPT, photoFileProblem } from './designPanelModel';
import { NO_TARGET_HINT } from './DesignPanelParts';
import { Note } from './Note';
import type { JSX } from 'react';

type PhotoState =
  | { kind: 'idle' }
  | { kind: 'working'; fileName: string }
  | { kind: 'done'; target: string }
  | { kind: 'error'; message: string };

function imageFrame(widthMm: number, heightMm: number, imported: ImportedImage) {
  const maxW = widthMm * 0.72;
  const maxH = heightMm * 0.5;
  const ratio = imported.widthPx / imported.heightPx;
  const wMm = Math.min(maxW, maxH * ratio);
  const hMm = Math.min(maxH, maxW / ratio);
  return {
    xMm: (widthMm - wMm) / 2,
    yMm: (heightMm - hMm) / 2,
    wMm,
    hMm,
  };
}

export function ProductPhotoSection({
  activeNode,
  fileInputRef,
  targetNodeId,
  onAnnouncement,
}: {
  activeNode: LabelNodeShape | null;
  fileInputRef: RefObject<HTMLInputElement | null>;
  targetNodeId(): string | null;
  onAnnouncement(message: string): void;
}): JSX.Element {
  const [photo, setPhoto] = useState<PhotoState>({ kind: 'idle' });
  const [photoDrag, setPhotoDrag] = useState(false);
  const photoDragDepth = useRef(0);
  const working = photo.kind === 'working';

  useEffect(() => {
    if (photo.kind !== 'done') return;
    const timer = window.setTimeout(() => setPhoto({ kind: 'idle' }), 2400);
    return () => window.clearTimeout(timer);
  }, [photo]);

  const addImage = async (file: File | undefined) => {
    if (!file) return;
    const problem = photoFileProblem(file);
    if (problem) {
      setPhoto({ kind: 'error', message: problem });
      return;
    }
    const nodeId = targetNodeId();
    const initial = useProjectStore.getState();
    if (!nodeId || !initial.nodes.some((node) => node.id === nodeId)) {
      setPhoto({
        kind: 'error',
        message: 'Choose a template or select a design before uploading a photo.',
      });
      return;
    }
    setPhoto({ kind: 'working', fileName: file.name });
    try {
      const imported = await importImageFile(file);
      const state = useProjectStore.getState();
      const node = state.nodes.find((candidate) => candidate.id === nodeId);
      if (!node) {
        setPhoto({ kind: 'idle' });
        return;
      }
      const placeholder = node.data.elements.find(
        (element) => element.type === 'image' && element.src === '',
      );
      state.setEditingLabel(node.id);
      if (placeholder?.type === 'image') {
        if (node.data.productId && state.products[node.data.productId]) {
          state.updateProduct(node.data.productId, { imageSrc: imported.src });
        } else {
          state.updateElement(node.id, placeholder.id, { src: imported.src });
        }
        state.setSelectedElements([placeholder.id]);
      } else {
        const element = createElement('image', {
          labelWidthMm: node.data.size.widthMm,
          labelHeightMm: node.data.size.heightMm,
        });
        if (element.type === 'image') {
          element.src = imported.src;
          element.fit = 'cover';
          element.frame = imageFrame(node.data.size.widthMm, node.data.size.heightMm, imported);
        }
        state.addElement(node.id, element);
      }
      setPhoto({ kind: 'done', target: node.data.name });
      onAnnouncement(`Photo added to ${node.data.name}.`);
    } catch (uploadError) {
      setPhoto({
        kind: 'error',
        message:
          uploadError instanceof Error ? uploadError.message : 'Could not import that image.',
      });
    }
  };

  const photoDragEvents = {
    onDragEnter: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      photoDragDepth.current += 1;
      setPhotoDrag(true);
    },
    onDragOver: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = activeNode && !working ? 'copy' : 'none';
    },
    onDragLeave: () => {
      photoDragDepth.current = Math.max(0, photoDragDepth.current - 1);
      if (photoDragDepth.current === 0) setPhotoDrag(false);
    },
    onDrop: (event: DragEvent<HTMLDivElement>) => {
      if (!dragHasFiles([...event.dataTransfer.types])) return;
      event.preventDefault();
      event.stopPropagation();
      photoDragDepth.current = 0;
      setPhotoDrag(false);
      if (working) return;
      void addImage(event.dataTransfer.files[0]);
    },
  };

  const photoTitle = photoDrag
    ? activeNode
      ? `Drop to add to ${activeNode.data.name}`
      : 'Select a design first'
    : photo.kind === 'working'
      ? 'Preparing photo…'
      : photo.kind === 'done'
        ? 'Photo added'
        : activeNode
          ? 'Upload product photo'
          : 'Select a design first';
  const photoSubtitle =
    photo.kind === 'working'
      ? `Optimising ${photo.fileName}`
      : photo.kind === 'done'
        ? `Placed on ${photo.target}`
        : 'Drop or browse · PNG, JPG or WebP';

  return (
    <section className="design-panel__section">
      <div className="design-panel__section-heading">
        <div>
          <strong>Product photo</strong>
          <span>{activeNode ? `Adding to ${activeNode.data.name}` : 'Select a design first'}</span>
        </div>
      </div>
      <div
        className={`design-panel__dropzone${photoDrag ? ' is-over' : ''}${photo.kind === 'error' ? ' has-error' : ''}${photo.kind === 'done' ? ' is-done' : ''}`}
        aria-busy={working}
        {...photoDragEvents}
      >
        <button
          tabIndex={working || !activeNode ? -1 : 0}
          className="design-panel__upload"
          disabled={working || !activeNode}
          title={activeNode ? undefined : NO_TARGET_HINT}
          onClick={() => fileInputRef.current?.click()}
          aria-label={
            activeNode
              ? `Upload product photo to ${activeNode.data.name}`
              : 'Upload product photo (select a design first)'
          }
        >
          <span className="design-panel__upload-icon">
            {working ? (
              <Loader2Icon className="lp-spin" size={18} />
            ) : photo.kind === 'done' ? (
              <CheckIcon size={18} />
            ) : (
              <ImagePlusIcon size={18} />
            )}
          </span>
          <span className="design-panel__upload-copy">
            <strong title={photoTitle}>{photoTitle}</strong>
            <small>{photoSubtitle}</small>
          </span>
        </button>
        {working ? (
          <span
            className="design-panel__progress"
            role="progressbar"
            aria-label="Optimising photo"
          />
        ) : null}
      </div>
      <input
        ref={fileInputRef}
        type="file"
        accept={PHOTO_ACCEPT}
        hidden
        onChange={(event) => {
          void addImage(event.target.files?.[0]);
          event.target.value = '';
        }}
      />
      {photo.kind === 'error' ? (
        <Note
          tone="error"
          onDismiss={() => setPhoto({ kind: 'idle' })}
          action={
            activeNode ? (
              <button
                tabIndex={0}
                type="button"
                className="lp-note__action"
                onClick={() => fileInputRef.current?.click()}
              >
                Choose another file
              </button>
            ) : null
          }
        >
          {photo.message}
        </Note>
      ) : null}
    </section>
  );
}
