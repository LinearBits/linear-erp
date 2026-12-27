import { useEffect, useId, useState } from 'react';
import type { JSX } from 'react';
import { SlidersHorizontalIcon, XIcon } from 'lucide-react';
import { leaveFieldThen, useModalDialog } from '../../hooks/useModalDialog';
import type { LabelElement } from '../../lib/types';
import { SHAPE_LABELS } from '../../lib/elementNames';
import { useProjectStore } from '../../store/projectStore';
import { tooltipProps } from '../app/useTooltip';
import { elementDisplayName, resolveDraft } from '../inspector/inspectorMath';
import './studioTools.css';

interface PropsDialogProps {
  open: boolean;
  onClose(): void;
}

function propsElement(state: ReturnType<typeof useProjectStore.getState>): LabelElement | null {
  const nodeId = state.editingLabelId;
  if (!nodeId) return null;
  const node = state.nodes.find((n) => n.id === nodeId);
  if (!node) return null;
  const [firstId] = state.selectedElementIds;
  if (!firstId) return null;
  return node.data.elements.find((el) => el.id === firstId) ?? null;
}

function typeLabel(element: LabelElement): string {
  const TYPE_LABELS: Record<string, string> = {
    text: 'Text',
    price: 'Price',
    image: 'Image',
    barcode: 'Barcode',
    qrcode: 'QR code',
    shape: 'Shape',
    line: 'Line',
  };
  const base = TYPE_LABELS[element.type] ?? element.type;
  if (element.type === 'shape') {
    const shapeName = SHAPE_LABELS[element.shape] ?? element.shape;
    return `${base} — ${shapeName}`;
  }
  return base;
}

const fmt = (value: number): string => {
  const rounded = Math.round(value * 100) / 100;
  return String(rounded);
};

export function PropsDialog({ open, onClose }: PropsDialogProps): JSX.Element | null {
  const dialogRef = useModalDialog<HTMLDivElement>(open, leaveFieldThen(onClose));
  const titleId = useId();

  const element = useProjectStore((state) => (open ? propsElement(state) : null));
  const nodeId = useProjectStore((state) => state.editingLabelId);
  const updateElement = useProjectStore((state) => state.updateElement);

  const [localName, setLocalName] = useState('');
  const [localX, setLocalX] = useState('');
  const [localY, setLocalY] = useState('');
  const [localW, setLocalW] = useState('');
  const [localH, setLocalH] = useState('');

  useEffect(() => {
    if (!element) return;
    setLocalName(elementDisplayName(element));
    setLocalX(fmt(element.frame.xMm));
    setLocalY(fmt(element.frame.yMm));
    setLocalW(fmt(element.frame.wMm));
    setLocalH(fmt(element.frame.hMm));
  }, [element]);

  if (!open || !element) return null;

  const commitName = () => {
    const name = localName.trim();
    if (nodeId && name && name !== elementDisplayName(element))
      updateElement(nodeId, element.id, { name }, 'rename');
  };

  const commitFrame = () => {
    if (!nodeId || element.locked) return;
    const { frame } = element;
    const typed = (text: string, current: number) =>
      resolveDraft(text, { text: fmt(current), value: current });
    const x = typed(localX, frame.xMm);
    const y = typed(localY, frame.yMm);
    const w = typed(localW, frame.wMm);
    const h = typed(localH, frame.hMm);
    if (x === null || y === null || w === null || h === null) return;
    if (w <= 0 || h <= 0) return;
    updateElement(
      nodeId,
      element.id,
      {
        frame: { ...frame, xMm: x, yMm: y, wMm: w, hMm: h },
      },
      `frame:${element.id}`,
    );
  };

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog props-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
      >
        <div className="dialog__header">
          <h2 id={titleId}>
            <SlidersHorizontalIcon size={16} style={{ marginInlineEnd: 8, verticalAlign: -2 }} />
            Element properties
          </h2>
          <button
            type="button"
            className="dialog__close"
            onClick={onClose}
            aria-label="Close element properties"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} />
          </button>
        </div>
        <div className="props-dialog__body">
          {/* Identity */}
          <div className="props-dialog__grid">
            <label htmlFor="props-name">Name</label>
            <input
              id="props-name"
              value={localName}
              onChange={(event) => setLocalName(event.target.value)}
              onBlur={commitName}
              onKeyDown={(event) => {
                if (event.key === 'Enter') commitName();
              }}
              spellCheck={false}
            />
            <label htmlFor="props-type">Type</label>
            <input id="props-type" value={typeLabel(element)} readOnly tabIndex={-1} />
          </div>

          {/* Position & Size */}
          <div className="props-dialog__section">
            <h3>Transform</h3>
            <div className="props-dialog__pair">
              <label>
                X (mm)
                <input
                  value={localX}
                  onChange={(event) => setLocalX(event.target.value)}
                  onBlur={commitFrame}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') commitFrame();
                  }}
                  inputMode="decimal"
                  disabled={element.locked === true}
                />
              </label>
              <label>
                Y (mm)
                <input
                  value={localY}
                  onChange={(event) => setLocalY(event.target.value)}
                  onBlur={commitFrame}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') commitFrame();
                  }}
                  inputMode="decimal"
                  disabled={element.locked === true}
                />
              </label>
            </div>
            <div className="props-dialog__pair" style={{ marginTop: 8 }}>
              <label>
                Width (mm)
                <input
                  value={localW}
                  onChange={(event) => setLocalW(event.target.value)}
                  onBlur={commitFrame}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') commitFrame();
                  }}
                  inputMode="decimal"
                  disabled={element.locked === true}
                />
              </label>
              <label>
                Height (mm)
                <input
                  value={localH}
                  onChange={(event) => setLocalH(event.target.value)}
                  onBlur={commitFrame}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') commitFrame();
                  }}
                  inputMode="decimal"
                  disabled={element.locked === true}
                />
              </label>
            </div>
          </div>

          {/* Metadata */}
          <div className="props-dialog__section">
            <h3>Metadata</h3>
            <dl className="props-dialog__meta">
              <dt>ID</dt>
              <dd>{element.id}</dd>
              <dt>Locked</dt>
              <dd>{element.locked ? 'Yes' : 'No'}</dd>
              <dt>Hidden</dt>
              <dd>{element.hidden ? 'Yes' : 'No'}</dd>
              <dt>Opacity</dt>
              <dd>
                {'opacity' in element ? `${Math.round((element.opacity ?? 1) * 100)}%` : '100%'}
              </dd>
            </dl>
          </div>
        </div>
        <div className="dialog__footer">
          <button tabIndex={0} type="button" className="button button--primary" onClick={onClose}>
            Done
          </button>
        </div>
      </div>
    </div>
  );
}
