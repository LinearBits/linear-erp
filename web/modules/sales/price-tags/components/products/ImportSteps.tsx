import type { JSX } from 'react';
import {
  AlertCircleIcon,
  AlertTriangleIcon,
  CheckIcon,
  CircleCheckIcon,
  CircleMinusIcon,
  HistoryIcon,
} from 'lucide-react';
import type { CurrencyCode } from '../../lib/types';
import {
  PRODUCT_FIELDS,
  type ColumnMapping,
  type ImportResult,
  type ParsedCsv,
  type ProductField,
} from '../../lib/csvImport';
import { formatMoney } from '../../lib/pricing';
import type { ColumnMappingState } from '../../lib/importProfiles';
import { tooltipProps } from '../app/useTooltip';
import {
  columnLetter,
  columnSamples,
  importSummary,
  mappedFieldCount,
  plural,
  type groupIssues,
  type ImportStep,
  type PriceListKind,
  type ProductMatch,
} from './importFlow';

const LARGE_IMPORT_THRESHOLD = 2000;
const PREVIEW_ROWS = 5;
const ISSUES_PER_GROUP = 6;

export function ImportMappingStep({
  parsed,
  mapping,
  mappingState,
  nameUnmapped,
  priceUnmapped,
  fieldForColumn,
  onSetColumnField,
  onResetAutomatic,
  onRestoreRemembered,
}: {
  parsed: ParsedCsv;
  mapping: ColumnMapping;
  mappingState: ColumnMappingState;
  nameUnmapped: boolean;
  priceUnmapped: boolean;
  fieldForColumn(column: number): ProductField | '';
  onSetColumnField(column: number, field: ProductField | ''): void;
  onResetAutomatic(): void;
  onRestoreRemembered(): void;
}): JSX.Element {
  return (
    <>
      <div className="import-map__summary">
        <span className={`lp-chip ${nameUnmapped ? 'lp-chip--red' : 'lp-chip--green'}`}>
          {nameUnmapped ? (
            <AlertCircleIcon size={11} aria-hidden="true" />
          ) : (
            <CheckIcon size={11} strokeWidth={3} aria-hidden="true" />
          )}
          Name {nameUnmapped ? 'required' : 'mapped'}
        </span>
        <span className={`lp-chip ${priceUnmapped ? 'lp-chip--amber' : 'lp-chip--green'}`}>
          {priceUnmapped ? (
            <AlertTriangleIcon size={11} aria-hidden="true" />
          ) : (
            <CheckIcon size={11} strokeWidth={3} aria-hidden="true" />
          )}
          Price {priceUnmapped ? 'not mapped' : 'mapped'}
        </span>
        <span className="import-map__count">
          {mappedFieldCount(mapping)} of {plural(parsed.headers.length, 'column')} will import
        </span>
      </div>
      {mappingState.remembered ? (
        <div className="lp-note lp-note--neutral import-map__profile" role="status">
          <HistoryIcon className="lp-note__icon" size={14} aria-hidden="true" />
          <div className="lp-note__body">
            {mappingState.source === 'profile' ? (
              <>
                <span>Using the column mapping from your last import of this file layout</span>
                <button
                  tabIndex={0}
                  type="button"
                  className="lp-note__action"
                  onClick={onResetAutomatic}
                >
                  Reset to automatic
                </button>
              </>
            ) : (
              <>
                <span>Columns mapped automatically</span>
                <button
                  tabIndex={0}
                  type="button"
                  className="lp-note__action"
                  onClick={onRestoreRemembered}
                >
                  Use your last import’s mapping
                </button>
              </>
            )}
          </div>
        </div>
      ) : null}
      <div className="import-dialog__table-wrap">
        <table className="import-map">
          <thead>
            <tr>
              <th scope="col">Column in your file</th>
              <th scope="col" className="import-map__samples-head">
                Sample values
              </th>
              <th scope="col">Imports as</th>
            </tr>
          </thead>
          <tbody>
            {parsed.headers.map((header, column) => {
              const field = fieldForColumn(column);
              const definition = PRODUCT_FIELDS.find((entry) => entry.id === field);
              const samples = columnSamples(parsed.rows, column);
              const letter = columnLetter(column);
              return (
                <tr key={column} className={field ? 'is-mapped' : 'is-skipped'}>
                  <th scope="row">
                    <span className="import-map__column">
                      <span className="import-map__letter">{letter}</span>
                      <span className="import-map__header" title={header}>
                        {header || 'Untitled column'}
                      </span>
                    </span>
                    <span className="import-map__samples-inline" title={samples[0]}>
                      {samples[0] ?? 'Empty'}
                    </span>
                  </th>
                  <td className="import-map__samples">
                    {samples.length > 0 ? (
                      samples.map((sample) => (
                        <span key={sample} title={sample}>
                          {sample}
                        </span>
                      ))
                    ) : (
                      <em>Empty</em>
                    )}
                  </td>
                  <td className="import-map__target">
                    <select
                      value={field}
                      aria-label={`Import column ${letter} (${header || 'untitled'}) as`}
                      onChange={(event) =>
                        onSetColumnField(column, event.target.value as ProductField | '')
                      }
                    >
                      <option value="">Skip column</option>
                      {PRODUCT_FIELDS.map((entry) => (
                        <option key={entry.id} value={entry.id}>
                          {entry.label}
                          {entry.required ? ' *' : ''}
                        </option>
                      ))}
                    </select>
                    {definition ? <small title={definition.hint}>{definition.hint}</small> : null}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {nameUnmapped && (
        <p className="lp-note lp-note--warning" role="status">
          <AlertTriangleIcon className="lp-note__icon" size={14} aria-hidden="true" />
          <span className="lp-note__body">
            <span>
              Map a column to <strong>Name</strong> to continue — every product needs one.
            </span>
          </span>
        </p>
      )}
    </>
  );
}

export function ImportPreviewStep({
  result,
  issueSummary,
  match,
  rowIssueCount,
  currency,
  locale,
}: {
  result: ImportResult;
  issueSummary: ReturnType<typeof groupIssues>;
  match: ProductMatch;
  rowIssueCount: number;
  currency: CurrencyCode;
  locale: string;
}): JSX.Element {
  return (
    <>
      <div className="import-stats">
        <div className="import-stat import-stat--ready">
          <CircleCheckIcon size={16} aria-hidden="true" />
          <strong>{match.products.length}</strong>
          <span>Ready to import</span>
        </div>
        <div className={`import-stat${result.issues.length > 0 ? ' import-stat--warn' : ''}`}>
          <AlertTriangleIcon size={16} aria-hidden="true" />
          <strong>{result.issues.length}</strong>
          <span>Issues</span>
        </div>
        <div className="import-stat">
          <CircleMinusIcon size={16} aria-hidden="true" />
          <strong>{result.skipped}</strong>
          <span>Skipped rows</span>
        </div>
      </div>
      {match.products.length > 0 ? (
        <p className="import-dialog__muted">{importSummary(match)}</p>
      ) : null}
      {issueSummary.fileIssues.map((issue) => (
        <p key={issue.message} className="lp-note lp-note--warning" role="status">
          <AlertTriangleIcon className="lp-note__icon" size={14} aria-hidden="true" />
          <span className="lp-note__body">{issue.message}</span>
        </p>
      ))}
      {result.skipped > 0 ? (
        <p className="import-dialog__muted">
          {result.skipped} row{result.skipped === 1 ? ' has' : 's have'} no name and will be
          skipped.
        </p>
      ) : null}
      {result.products.length > LARGE_IMPORT_THRESHOLD && (
        <p className="lp-note lp-note--warning" role="status">
          <AlertTriangleIcon className="lp-note__icon" size={14} aria-hidden="true" />
          <span className="lp-note__body">
            Large import — the canvas works best with under a few hundred products. You can still
            import, but consider splitting the file or filtering it first.
          </span>
        </p>
      )}
      {match.products.length > 0 ? (
        <div className="import-dialog__table-wrap">
          <table className="import-preview">
            <caption className="lp-sr-only">
              First {plural(Math.min(PREVIEW_ROWS, match.products.length), 'product')}
            </caption>
            <thead>
              <tr>
                <th scope="col">Product</th>
                <th scope="col" className="is-num">
                  Price
                </th>
                <th scope="col" className="is-num">
                  Was price
                </th>
                <th scope="col" className="import-preview__category">
                  Category
                </th>
              </tr>
            </thead>
            <tbody>
              {match.products.slice(0, PREVIEW_ROWS).map((product) => (
                <tr key={product.id}>
                  <td>
                    <span className="import-preview__name" title={product.name}>
                      {product.name}
                    </span>
                    {product.nameAr ? (
                      <span
                        className="import-preview__ar"
                        dir="rtl"
                        lang="ar"
                        title={product.nameAr}
                      >
                        {product.nameAr}
                      </span>
                    ) : null}
                  </td>
                  <td className="is-num">{formatMoney(product.price, currency, { locale })}</td>
                  <td className="is-num">
                    {product.oldPrice !== undefined ? (
                      <s>
                        {formatMoney(product.oldPrice, currency, {
                          locale,
                        })}
                      </s>
                    ) : (
                      <span className="import-preview__none">—</span>
                    )}
                  </td>
                  <td className="import-preview__category">
                    {product.category ?? <span className="import-preview__none">—</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {match.products.length > PREVIEW_ROWS ? (
            <p className="import-preview__more">
              +{plural(match.products.length - PREVIEW_ROWS, 'more product')}
            </p>
          ) : null}
        </div>
      ) : null}
      {issueSummary.groups.length > 0 && (
        <div className="import-issues">
          <h3>
            Rows to check
            <span className="lp-chip lp-chip--amber">{rowIssueCount}</span>
          </h3>
          {issueSummary.groups.map((group) => (
            <div key={group.field} className="import-issues__group">
              <p className="import-issues__field">
                {group.label}
                <span>{plural(group.count, 'row')}</span>
              </p>
              <ul className="import-dialog__issues">
                {group.issues.slice(0, ISSUES_PER_GROUP).map((issue, index) => (
                  <li key={`${issue.row}-${index}`}>
                    <span className="import-dialog__issue-row">Row {issue.row}</span>
                    {issue.message}
                  </li>
                ))}
                {group.count > ISSUES_PER_GROUP && (
                  <li className="import-dialog__issue-more">
                    …and {group.count - ISSUES_PER_GROUP} more
                  </li>
                )}
              </ul>
            </div>
          ))}
        </div>
      )}
    </>
  );
}

function delimiterName(delimiter: string): string {
  if (delimiter === '\t') return 'Tab';
  if (delimiter === ';') return 'Semicolon';
  if (delimiter === ',') return 'Comma';
  return `"${delimiter}"`;
}

export function ImportDialogFooter({
  step,
  parseError,
  hasInput,
  parsed,
  parsedKind,
  activeSheetName,
  nameUnmapped,
  matchCount,
  onClose,
  onContinueFromInput,
  onSetStep,
  onImportNow,
}: {
  step: ImportStep;
  parseError: string | null;
  hasInput: boolean;
  parsed: ParsedCsv | null;
  parsedKind: PriceListKind;
  activeSheetName: string;
  nameUnmapped: boolean;
  matchCount: number | null;
  onClose(): void;
  onContinueFromInput(): void;
  onSetStep(step: ImportStep): void;
  onImportNow(): void;
}): JSX.Element {
  return (
    <div className="dialog__footer">
      {step === 'input' && (
        <>
          {parseError && (
            <span className="dialog__error" role="alert">
              {parseError}
            </span>
          )}
          <button tabIndex={0} type="button" className="button" onClick={onClose}>
            Cancel
          </button>
          <button
            type="button"
            className="button button--primary"
            disabled={!hasInput}
            tabIndex={!hasInput ? -1 : 0}
            {...tooltipProps('Continue', 'mod+enter')}
            onClick={onContinueFromInput}
          >
            Continue
          </button>
        </>
      )}
      {step === 'mapping' && parsed && (
        <>
          <span className="dialog__hint">
            {plural(parsed.rows.length, 'row')}
            {parsedKind === 'xlsx'
              ? ` · Sheet: ${activeSheetName}`
              : parsedKind === 'json'
                ? ' · JSON'
                : ` · Delimiter: ${delimiterName(parsed.delimiter)}`}
          </span>
          <button tabIndex={0} type="button" className="button" onClick={() => onSetStep('input')}>
            Back
          </button>
          <button
            type="button"
            className="button button--primary"
            disabled={nameUnmapped}
            tabIndex={nameUnmapped ? -1 : 0}
            {...tooltipProps('Continue', 'mod+enter')}
            onClick={() => onSetStep('preview')}
          >
            Continue
          </button>
        </>
      )}
      {step === 'preview' && matchCount !== null && (
        <>
          <button
            tabIndex={0}
            type="button"
            className="button"
            onClick={() => onSetStep('mapping')}
          >
            Back
          </button>
          <button
            type="button"
            className="button button--primary"
            disabled={matchCount === 0}
            tabIndex={0}
            {...tooltipProps('Import', 'mod+enter')}
            onClick={onImportNow}
          >
            Import {plural(matchCount, 'product')}
          </button>
        </>
      )}
    </div>
  );
}
