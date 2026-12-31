import {
  reportCrash as baseReportCrash,
  type TelemetryErrorContext as BaseTelemetryErrorContext,
} from '@linearbits/shell-kit/telemetry';

export interface TelemetryErrorContext {
  readonly source?: string;
  readonly where?: string;
  readonly action?: string;
  readonly tags?: Readonly<Record<string, string>>;
  readonly extra?: Record<string, unknown>;
}

export function reportCrash(error: unknown, context: TelemetryErrorContext): void {
  const mapped: BaseTelemetryErrorContext = {
    source: context.source ?? context.where ?? 'erp',
    ...(context.action ? { action: context.action } : {}),
    ...(context.extra || context.tags
      ? { extra: { ...(context.tags ?? {}), ...(context.extra ?? {}) } }
      : {}),
  };
  baseReportCrash(error, mapped);
}
