import { Fragment, useEffect, useId, useMemo, useRef, useState } from 'react';
import {
  AlertCircleIcon,
  AlertTriangleIcon,
  ImageOffIcon,
  ImagePlusIcon,
  ImagesIcon,
  ScanBarcodeIcon,
  XIcon,
} from 'lucide-react';
import { useUnsavedChanges } from '@linearbits/sdk/ui';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import { useModalDialog } from '../../hooks/useModalDialog';
import {
  BULK_PHOTO_MAX_BYTES,
  BULK_PHOTO_MAX_EDGE,
  importImageFile,
  type ImportedImage,
} from '../../lib/imageImport';
import { estimateUsageBytes, STORAGE_BUDGET_BYTES } from '../../lib/storage';
import { tooltipProps } from '../app/useTooltip';
import { dragHasFiles, PHOTO_ACCEPT } from '../design/designPanelModel';
import { plural } from './importFlow';
import {
  appendPhotoRows,
  assignPhotoRow,
  importablePhotoRows,
  newPhotoFiles,
  PHOTO_METHOD_LABELS,
  photoImportNotice,
  photoProgressLabel,
  photoStorageProblem,
  productOptionLabel,
  projectedStorageBytes,
  summarizePhotoRows,
  type PhotoRow,
} from './photoMatchModel';
import '../design/designPanel.css';
import './products.css';
import type { JSX } from 'react';

type Phase =
  | { kind: 'review' }
  | { kind: 'working'; done: number; total: number }
  | {
      kind: 'finished';
      notice: string;
      applied: number;
      failures: FailedPhoto[];
    };

interface FailedPhoto {
  name: string;
  message: string;
}

function yieldToBrowser(): Promise<void> {
  return new Promise((resolve) => {
    window.setTimeout(resolve, 0);
  });
}

function methodChip(row: PhotoRow): JSX.Element {
  if (row.problem !== null) {
    return <span className="lp-chip lp-chip--red">Can’t use</span>;
  }
  if (row.method === null) {
    return <span className="lp-chip lp-chip--amber">Not matched</span>;
  }
  return (
    <span className={`lp-chip ${row.method === 'manual' ? 'lp-chip--violet' : 'lp-chip--green'}`}>
      {PHOTO_METHOD_LABELS[row.method]}
    </span>
  );
}

export function PhotoMatchDialog({
  open,
  initialFiles,
  onClose,
  onImported,
}: {
  open: boolean;
  initialFiles: readonly File[];
  onClose(): void;
  onImported?: ((notice: string) => void) | undefined;
}): JSX.Element | null {
  const baseId = useId();
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const ordered = useMemo(
    () => orderedProducts({ products, productOrder }),
    [products, productOrder],
  );

  const [files, setFiles] = useState<File[]>(() => newPhotoFiles([], initialFiles));
  const [rows, setRows] = useState<PhotoRow[]>(() => appendPhotoRows([], files, ordered));
  const [phase, setPhase] = useState<Phase>({ kind: 'review' });
  const [error, setError] = useState<string | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const [thumbs, setThumbs] = useState<ReadonlyMap<File, string>>(() => new Map());
  const dragDepth = useRef(0);
  const fileRef = useRef<HTMLInputElement>(null);
  const chooseRef = useRef<HTMLButtonElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const firstSelectRef = useRef<HTMLSelectElement>(null);
  const cache = useRef(new Map<File, ImportedImage>());
  const cancelled = useRef(false);

  const [handPicked, setHandPicked] = useState(false);
  const working = phase.kind === 'working';

  const { guard, prompt } = useUnsavedChanges(handPicked && phase.kind === 'review', {
    body: 'The products you picked for these photos have not been saved.',
  });
  const close = () => guard(leave);
  const leave = () => {
    cancelled.current = true;
    if (phase.kind === 'finished' && phase.applied > 0) {
      onImported?.(phase.notice);
    }
    onClose();
  };
  const firstUsableIndex = rows.find((row) => row.problem === null)?.fileIndex;
  const dialogRef = useModalDialog<HTMLDivElement>(
    open,
    close,
    rows.length === 0 ? chooseRef : firstUsableIndex === undefined ? addRef : firstSelectRef,
  );

  useEffect(() => () => void (cancelled.current = true), []);

  useEffect(() => {
    const urls = new Map(files.map((file) => [file, URL.createObjectURL(file)]));
    setThumbs(urls);
    return () => {
      for (const url of urls.values()) URL.revokeObjectURL(url);
    };
  }, [files]);

  useEffect(() => {
    if (!open) return;
    const prevent = (event: DragEvent) => event.preventDefault();
    window.addEventListener('dragover', prevent);
    window.addEventListener('drop', prevent);
    return () => {
      window.removeEventListener('dragover', prevent);
      window.removeEventListener('drop', prevent);
    };
  }, [open]);

  const productOptions = useMemo(
    () =>
      ordered.map((product) => (
        <option key={product.id} value={product.id}>
          {productOptionLabel(product)}
        </option>
      )),
    [ordered],
  );

  if (!open) return null;

  const summary = summarizePhotoRows(rows, products);

  const addFiles = (added: readonly File[]) => {
    if (working || phase.kind === 'finished') return;
    const fresh = newPhotoFiles(files, added);
    if (fresh.length === 0) return;
    setFiles([...files, ...fresh]);
    setRows(appendPhotoRows(rows, fresh, ordered));
    setError(null);
  };

  const runImport = async () => {
    const targets = importablePhotoRows(rows, products);
    if (targets.length === 0) return;
    cancelled.current = false;
    setError(null);
    const imported: Array<{ productId: string; imageSrc: string }> = [];
    const failures: FailedPhoto[] = [];

    for (let index = 0; index < targets.length; index += 1) {
      setPhase({ kind: 'working', done: index, total: targets.length });
      await yieldToBrowser();
      if (cancelled.current) return;
      const row = targets[index];
      const file = files[row!.fileIndex];
      try {
        let image = cache.current.get(file!);
        if (!image) {
          image = await importImageFile(file!, {
            maxEdge: BULK_PHOTO_MAX_EDGE,
            maxBytes: BULK_PHOTO_MAX_BYTES,
          });
          cache.current.set(file!, image);
        }
        imported.push({ productId: row!.productId, imageSrc: image.src });
      } catch (importError) {
        failures.push({
          name: file!.name,
          message:
            importError instanceof Error ? importError.message : 'Could not read that image.',
        });
      }
    }
    if (cancelled.current) return;

    // Anything that throws past the per-file loop would otherwise strand the
    // dialog in its progress phase with the rejection swallowed.
    try {
      const store = useProjectStore.getState();
      const entries = imported.filter((entry) => Object.hasOwn(store.products, entry.productId));
      const projected = projectedStorageBytes(
        estimateUsageBytes(),
        entries.map((entry) => ({
          imageSrc: entry.imageSrc,
          previousSrc: store.products[entry.productId]!.imageSrc,
        })),
      );
      const storageProblem = photoStorageProblem(projected, STORAGE_BUDGET_BYTES);
      if (storageProblem) {
        setPhase({ kind: 'review' });
        setError(storageProblem);
        return;
      }

      store.setProductImages(entries);
      const notice = photoImportNotice(
        entries.length,
        failures.map((failure) => failure.name),
      );
      if (failures.length === 0) {
        onImported?.(notice);
        onClose();
        return;
      }
      setPhase({
        kind: 'finished',
        notice,
        applied: entries.length,
        failures,
      });
    } catch (applyError) {
      if (cancelled.current) return;
      setPhase({ kind: 'review' });
      setError(
        applyError instanceof Error && applyError.message
          ? applyError.message
          : "Couldn't add those photos. Try again with fewer at a time.",
      );
    }
  };

  const usableCount = rows.length - summary.unusable;

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !working) close();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog dialog--wide import-dialog photo-match"
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${baseId}-title`}
        aria-describedby={`${baseId}-subtitle`}
        aria-busy={working}
        tabIndex={-1}
        onDragEnter={(event) => {
          if (!dragHasFiles([...event.dataTransfer.types])) return;
          event.preventDefault();
          dragDepth.current += 1;
          setDragOver(true);
        }}
        onDragOver={(event) => {
          if (!dragHasFiles([...event.dataTransfer.types])) return;
          event.preventDefault();
          event.dataTransfer.dropEffect = working ? 'none' : 'copy';
        }}
        onDragLeave={() => {
          dragDepth.current = Math.max(0, dragDepth.current - 1);
          if (dragDepth.current === 0) setDragOver(false);
        }}
        onDrop={(event) => {
          event.preventDefault();
          dragDepth.current = 0;
          setDragOver(false);
          addFiles([...event.dataTransfer.files]);
        }}
      >
        <div className="dialog__header">
          <div className="import-dialog__heading">
            <h2 id={`${baseId}-title`}>Match product photos</h2>
            <p id={`${baseId}-subtitle`}>
              <ScanBarcodeIcon size={12} aria-hidden="true" />
              Name each file by barcode, SKU or product name.
            </p>
          </div>
          <button
            type="button"
            className="dialog__close"
            aria-label="Close photo matching"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
            onClick={close}
          >
            <XIcon size={18} />
          </button>
        </div>

        <div className="dialog__body">
          <input
            ref={fileRef}
            type="file"
            accept={PHOTO_ACCEPT}
            multiple
            hidden
            onChange={(event) => {
              addFiles([...(event.target.files ?? [])]);
              event.target.value = '';
            }}
          />

          {ordered.length === 0 ? (
            <p className="lp-note lp-note--warning photo-match__top-note">
              <AlertTriangleIcon className="lp-note__icon" size={14} aria-hidden="true" />
              <span className="lp-note__body">
                This project has no products yet. Import or add products first, then match their
                photos.
              </span>
            </p>
          ) : null}

          {error ? (
            <p className="lp-note lp-note--error photo-match__top-note" role="alert">
              <AlertCircleIcon className="lp-note__icon" size={14} aria-hidden="true" />
              <span className="lp-note__body">{error}</span>
            </p>
          ) : null}

          {phase.kind === 'finished' ? (
            <div className="photo-match__result" role="status">
              <p className="lp-note lp-note--warning">
                <AlertTriangleIcon className="lp-note__icon" size={14} aria-hidden="true" />
                <span className="lp-note__body">{phase.notice}</span>
              </p>
              <ul className="photo-match__failures">
                {phase.failures.map((failure, index) => (
                  <li key={`${failure.name}-${index}`}>
                    <strong dir="ltr">{failure.name}</strong>
                    <span>{failure.message}</span>
                  </li>
                ))}
              </ul>
            </div>
          ) : rows.length === 0 ? (
            <div className={`import-drop${dragOver ? ' is-over' : ''}`}>
              <span className="import-drop__icon" aria-hidden="true">
                <ImagesIcon size={20} />
              </span>
              <strong>{dragOver ? 'Drop to match these photos' : 'Drop photos here'}</strong>
              <span className="import-drop__hint">
                PNG, JPG or WebP named like 6221031492105.jpg, TS-1042.png or basmati-rice-1kg.webp
              </span>
              <button
                tabIndex={0}
                ref={chooseRef}
                type="button"
                className="button button--small"
                onClick={() => fileRef.current?.click()}
              >
                <ImagePlusIcon size={13} aria-hidden="true" />
                Choose photos
              </button>
            </div>
          ) : (
            <>
              <div className="import-map__summary photo-match__summary">
                <span
                  className={`lp-chip ${summary.toImport > 0 ? 'lp-chip--green' : 'lp-chip--amber'}`}
                >
                  {summary.toImport} of {usableCount} matched
                </span>
                {summary.unmatched.length > 0 ? (
                  <span className="lp-chip lp-chip--amber">
                    {summary.unmatched.length} not matched
                  </span>
                ) : null}
                {summary.unusable > 0 ? (
                  <span className="lp-chip lp-chip--red">{summary.unusable} can’t be used</span>
                ) : null}
                {summary.replacing > 0 ? (
                  <span className="import-map__count">
                    {plural(summary.replacing, 'photo')} will replace a current one
                  </span>
                ) : null}
                <button
                  tabIndex={working ? -1 : 0}
                  ref={addRef}
                  type="button"
                  className="button button--small photo-match__add"
                  disabled={working}
                  onClick={() => fileRef.current?.click()}
                >
                  <ImagePlusIcon size={13} aria-hidden="true" />
                  Add photos
                </button>
              </div>
              <div
                className={`import-dialog__table-wrap photo-match__table-wrap${dragOver ? ' is-over' : ''}`}
              >
                <table className="import-map photo-match__table">
                  <thead>
                    <tr>
                      <th scope="col">Photo</th>
                      <th scope="col">Product</th>
                      <th scope="col" className="photo-match__method-head">
                        Matched by
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => {
                      const file = files[row.fileIndex];
                      const thumb = file ? thumbs.get(file) : undefined;
                      const product = row.productId !== null ? products[row.productId] : undefined;
                      const noteId = `${baseId}-note-${row.fileIndex}`;
                      return (
                        <tr
                          key={row.fileIndex}
                          className={product ? 'is-mapped' : 'is-skipped photo-match__open'}
                        >
                          <th scope="row">
                            <span className="photo-match__file">
                              <span className="photo-match__thumb" aria-hidden="true">
                                {row.problem === null && thumb ? (
                                  <img src={thumb} alt="" loading="lazy" decoding="async" />
                                ) : (
                                  <ImageOffIcon size={16} />
                                )}
                              </span>
                              <span className="photo-match__file-copy">
                                <bdi className="photo-match__name" dir="ltr" title={row.fileName}>
                                  {row.fileName}
                                </bdi>
                                <span className="photo-match__method-inline">
                                  {methodChip(row)}
                                </span>
                              </span>
                            </span>
                          </th>
                          <td className="import-map__target photo-match__target">
                            {row.problem !== null ? (
                              <small className="photo-match__problem">{row.problem}</small>
                            ) : (
                              <>
                                <select
                                  ref={
                                    row.fileIndex === firstUsableIndex ? firstSelectRef : undefined
                                  }
                                  value={product?.id ?? ''}
                                  disabled={working}
                                  aria-label={`Product for ${row.fileName}`}
                                  aria-describedby={row.note ? noteId : undefined}
                                  onChange={(event) => {
                                    setHandPicked(true);
                                    setRows((current) =>
                                      assignPhotoRow(
                                        current,
                                        row.fileIndex,
                                        event.target.value || null,
                                      ),
                                    );
                                  }}
                                >
                                  <option value="">No product (skip)</option>
                                  {productOptions}
                                </select>
                                {row.note ? (
                                  <small id={noteId}>{row.note}</small>
                                ) : product?.imageSrc ? (
                                  <small>Replaces the current photo.</small>
                                ) : null}
                              </>
                            )}
                          </td>
                          <td className="photo-match__method">{methodChip(row)}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              {summary.unmatched.length > 0 ? (
                <p className="lp-note lp-note--neutral photo-match__unmatched">
                  <span className="lp-note__body">
                    <strong>Not matched:</strong>
                    <span>
                      {summary.unmatched.map((fileName, index) => (
                        <Fragment key={`${index}-${fileName}`}>
                          {index === 0 ? null : ', '}
                          <bdi dir="ltr">{fileName}</bdi>
                        </Fragment>
                      ))}
                    </span>
                  </span>
                </p>
              ) : null}
            </>
          )}
        </div>

        <div className="dialog__footer">
          {phase.kind === 'finished' ? (
            <button tabIndex={0} type="button" className="button button--primary" onClick={close}>
              Done
            </button>
          ) : (
            <>
              {working ? (
                <span className="dialog__hint photo-match__progress">
                  <span role="status">{photoProgressLabel(phase.done, phase.total)}</span>
                  <progress
                    max={phase.total}
                    value={phase.done}
                    aria-label="Photo import progress"
                  />
                </span>
              ) : rows.length > 0 ? (
                <span className="dialog__hint">
                  {summary.toImport === 0
                    ? 'Pick a product for at least one photo.'
                    : `Photos are downscaled to ${BULK_PHOTO_MAX_EDGE} px to fit browser storage.`}
                </span>
              ) : null}
              <button tabIndex={0} type="button" className="button" onClick={close}>
                Cancel
              </button>
              <button
                tabIndex={0}
                type="button"
                className="button button--primary"
                disabled={working || summary.toImport === 0}
                onClick={() => void runImport()}
              >
                {summary.toImport > 0 ? `Add ${plural(summary.toImport, 'photo')}` : 'Add photos'}
              </button>
            </>
          )}
        </div>
      </div>
      {prompt}
    </div>
  );
}
