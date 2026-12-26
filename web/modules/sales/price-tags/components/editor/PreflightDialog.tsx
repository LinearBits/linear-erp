import { useEffect, useId, useMemo, useRef, useState } from 'react';
import type { CSSProperties, JSX } from 'react';
import {
  AlertTriangleIcon,
  CheckCircle2Icon,
  ChevronRightIcon,
  DownloadIcon,
  PackageIcon,
  PaletteIcon,
  ScanSearchIcon,
  XIcon,
  XCircleIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  buildPreflightReport,
  type PreflightCheck,
  type PreflightStatus,
  type PreflightTarget,
} from '../../lib/preflight';
import { useModalDialog } from '../../hooks/useModalDialog';
import type { LabelNodeShape, Product } from '../../lib/types';
import { useProjectStore } from '../../store/projectStore';
import { tooltipProps } from '../app/useTooltip';
import { pluralize, sortChecksBySeverity, summarizeChecks } from './editorChrome';
import { PREFLIGHT_JUMP_LIMIT, preflightJumps, splitJumps } from './preflightTargets';
import './studioTools.css';

const STATUS_ICON: Record<PreflightStatus, LucideIcon> = {
  pass: CheckCircle2Icon,
  warning: AlertTriangleIcon,
  error: XCircleIcon,
};

const JUMP_ICON: Record<PreflightTarget['kind'], LucideIcon> = {
  design: ScanSearchIcon,
  product: PackageIcon,
  brand: PaletteIcon,
};

function jumpKey(target: PreflightTarget): string {
  switch (target.kind) {
    case 'product':
      return `product:${target.productId}`;
    case 'brand':
      return 'brand';
    default:
      return `design:${target.nodeId}:${target.elementId ?? ''}`;
  }
}

const STATUS_TEXT: Record<PreflightStatus, string> = {
  pass: 'Passed',
  warning: 'Warning',
  error: 'Error',
};

interface PreflightDialogProps {
  onClose(): void;
  onExport(): void;
  /** Closes the report and opens the design, element or product to fix. */
  onJump(target: PreflightTarget): void;
}

export function PreflightDialog({
  open,
  ...props
}: PreflightDialogProps & { open: boolean }): JSX.Element | null {
  return open ? <PreflightReport {...props} /> : null;
}

function PreflightCheckItem({
  check,
  nodes,
  products,
  onJump,
}: {
  check: PreflightCheck;
  nodes: LabelNodeShape[];
  products: Record<string, Product>;
  onJump(target: PreflightTarget): void;
}): JSX.Element {
  const [expanded, setExpanded] = useState(false);
  const jumpsRef = useRef<HTMLSpanElement>(null);
  const jumps = useMemo(
    () => (check.status === 'pass' ? [] : preflightJumps(check.targets, nodes, products)),
    [check.status, check.targets, nodes, products],
  );
  const { shown, hidden } = splitJumps(jumps, expanded);

  useEffect(() => {
    if (!expanded) return;
    const jumps = jumpsRef.current?.querySelectorAll<HTMLButtonElement>('button');
    jumps?.[PREFLIGHT_JUMP_LIMIT]?.focus();
  }, [expanded]);
  const Icon = STATUS_ICON[check.status];
  return (
    <li data-status={check.status}>
      <Icon size={16} aria-hidden="true" />
      <span>
        <strong>
          <span className="sr-only">{STATUS_TEXT[check.status]}: </span>
          {check.label}
        </strong>
        <small>{check.detail}</small>
        {shown.length > 0 ? (
          <span
            ref={jumpsRef}
            className="preflight-dialog__jumps"
            role="group"
            aria-label={`Fix: ${check.label}`}
          >
            {shown.map((jump) => {
              const JumpIcon = JUMP_ICON[jump.target.kind];
              return (
                <button
                  tabIndex={0}
                  key={jumpKey(jump.target)}
                  type="button"
                  className="preflight-dialog__jump"
                  aria-label={jump.description}
                  title={jump.description}
                  onClick={() => onJump(jump.target)}
                >
                  <JumpIcon size={12} aria-hidden="true" />
                  <span dir="auto">{jump.label}</span>
                </button>
              );
            })}
            {hidden > 0 ? (
              <button
                tabIndex={0}
                type="button"
                className="preflight-dialog__jump preflight-dialog__jump--more"
                aria-label={`Show ${hidden} more for ${check.label}`}
                onClick={() => setExpanded(true)}
              >
                +{hidden} more
              </button>
            ) : null}
          </span>
        ) : null}
      </span>
    </li>
  );
}

function PreflightReport({ onClose, onExport, onJump }: PreflightDialogProps): JSX.Element {
  const nodes = useProjectStore((state) => state.nodes);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const settings = useProjectStore((state) => state.settings);
  const report = useMemo(
    () => buildPreflightReport({ nodes, products, productOrder, settings }),
    [nodes, products, productOrder, settings],
  );
  const checks = useMemo(() => sortChecksBySeverity(report.checks), [report.checks]);
  const failing = checks.filter((check) => check.status !== 'pass');
  const passed = checks.filter((check) => check.status === 'pass');
  const counts = useMemo(() => summarizeChecks(report.checks), [report.checks]);
  const dialogRef = useModalDialog<HTMLDivElement>(true, onClose);
  const titleId = useId();

  const tone = report.ready ? (counts.warning > 0 ? 'warning' : 'ready') : 'blocked';
  const headline = report.ready
    ? counts.warning > 0
      ? 'Ready, with a few things to review'
      : 'Ready to export'
    : 'Needs attention before printing';

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog preflight-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
      >
        <div className="dialog__header">
          <h2 id={titleId}>Campaign preflight</h2>
          <button
            type="button"
            className="dialog__close"
            onClick={onClose}
            aria-label="Close campaign preflight"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} />
          </button>
        </div>
        <div className="dialog__body">
          <div className="preflight-dialog__score" data-tone={tone}>
            <span
              className="preflight-dialog__ring"
              style={{ '--pt-score': report.score } as CSSProperties}
              role="img"
              aria-label={`Quality score ${report.score} out of 100`}
            >
              <strong>{report.score}</strong>
            </span>
            <span className="preflight-dialog__summary">
              <b>{headline}</b>
              <small>
                {pluralize(counts.pass, 'check')} passed
                {counts.warning > 0 ? ` · ${pluralize(counts.warning, 'warning')}` : ''}
                {counts.error > 0 ? ` · ${pluralize(counts.error, 'blocker')}` : ''}
              </small>
            </span>
          </div>
          {failing.length > 0 ? (
            <ul
              className="preflight-dialog__checks preflight-dialog__checks--issues"
              aria-label="Checks to review"
            >
              {failing.map((check) => (
                <PreflightCheckItem
                  key={check.id}
                  check={check}
                  nodes={nodes}
                  products={products}
                  onJump={onJump}
                />
              ))}
            </ul>
          ) : null}
          {passed.length > 0 ? (
            <details className="preflight-dialog__passed" open={failing.length === 0}>
              <summary>
                <ChevronRightIcon size={14} aria-hidden="true" />
                {pluralize(passed.length, 'passed check')}
              </summary>
              <ul className="preflight-dialog__checks" aria-label="Passed checks">
                {passed.map((check) => (
                  <PreflightCheckItem
                    key={check.id}
                    check={check}
                    nodes={nodes}
                    products={products}
                    onJump={onJump}
                  />
                ))}
              </ul>
            </details>
          ) : null}
        </div>
        <div className="dialog__footer">
          <button tabIndex={0} type="button" className="button" onClick={onClose}>
            Keep editing
          </button>
          <button
            tabIndex={0}
            type="button"
            className="button button--primary"
            onClick={() => {
              onClose();
              onExport();
            }}
          >
            <DownloadIcon size={15} />
            {report.ready ? 'Export' : 'Export anyway'}
          </button>
        </div>
      </div>
    </div>
  );
}
