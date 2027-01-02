import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  cn,
  DialogShortcutHint,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  INPUT_CLS,
  QuickFillChips,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { addAttachment, ATTACHMENT_ACCEPT } from '@erp-platform/api/attachments';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../../lib/errors';
import { DOCUMENT_TYPES } from '../../lib/staffDocuments';

const FORM_ID = 'hr-add-document-form';

/**
 * Adds a document with its scan. Mount it per document (`key={requestId}`): the
 * id makes a retry add it once. The scan follows the document, so when only the
 * scan fails, the document stays and the message says so.
 */
export function AddDocumentSheet({
  requestId,
  employeeId,
  own = false,
  onClose,
}: {
  readonly requestId: string;
  readonly employeeId: string;
  /** The document is the caller's own. */
  readonly own?: boolean | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const [type, setType] = useState('');
  const [title, setTitle] = useState('');
  const [number, setNumber] = useState('');
  const [issued, setIssued] = useState('');
  const [expires, setExpires] = useState('');
  const [scan, setScan] = useState<File | null>(null);
  const [wrong, setWrong] = useState<'type' | 'title' | 'expires' | null>(null);
  const [failedTries, setFailedTries] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const tabIds = useMemo(() => ['details', 'dates'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: requestId });
  useEffect(() => {
    if (failedTries > 0) focusFirstInvalid(formRef.current);
  }, [failedTries]);
  const { guard, prompt } = useUnsavedChanges(
    [type, title, number, issued, expires].some((v) => v !== '') || scan !== null,
    { body: 'The document has not been saved.' },
  );
  const close = () => {
    if (!saving) guard(onClose);
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    setError(null);
    const problem = !type
      ? 'type'
      : type === 'other' && !title.trim()
        ? 'title'
        : issued && expires && expires < issued
          ? 'expires'
          : null;
    setWrong(problem);
    if (problem) {
      tabs.setActiveTab(problem === 'expires' ? 'dates' : 'details');
      setFailedTries((n) => n + 1);
      return;
    }
    setSaving(true);
    try {
      const saved = await createEntity(
        'EmployeeDocument',
        {
          employee_id: employeeId,
          doc_type: type,
          ...(title.trim() ? { title: title.trim() } : {}),
          ...(number.trim() ? { id_number: number.trim() } : {}),
          ...(issued ? { issued_on: issued } : {}),
          ...(expires ? { expires_on: expires } : {}),
        },
        requestId,
      );
      const kept =
        !scan ||
        (await addAttachment('EmployeeDocument', String(saved.id), scan, {
          uploadId: requestId,
        }).then(
          () => true,
          () => false,
        ));
      if (kept) toast.push('Document added', 'success');
      else
        toast.push(
          'The document is saved, but its scan was not kept. Open the document to add it again.',
          'error',
        );
      invalidateErpResources('entity:EmployeeDocument:');
      invalidateErpResources('hr:staff-dates');
      onClose();
    } catch (err) {
      setError(errorText(err, 'The document was not saved.'));
    } finally {
      setSaving(false);
    }
  };
  const detailsErr = wrong === 'type' || wrong === 'title';
  const detailsReady = Boolean(type && (type !== 'other' || title.trim()));
  const datesErr = wrong === 'expires';
  const datesSet = (issued ? 1 : 0) + (expires ? 1 : 0) + (scan ? 1 : 0);
  const stepTabItems: readonly DialogStepTabItem<'details' | 'dates'>[] = [
    {
      id: 'details',
      label: 'Details',
      description: detailsErr
        ? '1 error'
        : detailsReady
          ? (DOCUMENT_TYPES.find((o) => o.value === type)?.label ?? 'Selected')
          : 'Required',
      status: detailsErr ? 'error' : detailsReady ? 'complete' : 'pending',
    },
    {
      id: 'dates',
      label: 'Dates & File',
      description: datesErr
        ? '1 error'
        : scan
          ? scan.name
          : datesSet > 0
            ? `${datesSet} set`
            : 'Optional',
      status: datesErr ? 'error' : datesSet > 0 ? 'complete' : 'optional',
    },
  ];

  return (
    <Sheet
      size="lg"
      open
      onClose={close}
      title="Add a document"
      subtitle={
        own
          ? 'Only you and the people who check staff documents can open it.'
          : 'Only the employee and the people who check staff documents can open it.'
      }
      scrollResetKey={tabs.activeTab}
      tabs={
        <DialogStepTabs
          idPrefix={FORM_ID}
            surface="overlay"
          aria-label="Form sections"
          items={stepTabItems}
          value={tabs.activeTab}
          onChange={tabs.setActiveTab}
        />
      }
      shortcutHint={null}
      footer={
        <DialogStepFooter
          stepIndex={tabs.stepIndex}
          stepCount={tabs.stepCount}
          nextStepLabel={tabs.nextTabId === 'dates' ? 'Dates & File' : undefined}
          onBack={tabs.goBack}
          onNext={tabs.goNext}
          onCancel={close}
          leading={<DialogShortcutHint label="to add" />}
          formId={FORM_ID}
          submitLabel="Add document"
          submittingLabel="Saving…"
          submitting={saving}
          allowEarlySubmit
        />
      }
    >
      <form
        ref={formRef}
        id={FORM_ID}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        {tabs.activeTab === 'details' ? (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(FORM_ID, 'details')}>
            <Field
              label="Document"
              required
              error={wrong === 'type' ? 'Choose what kind of document it is.' : undefined}
            >
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={type}
                required
                disabled={saving}
                onChange={(e) => setType(e.target.value)}
              >
                <option value="">Choose…</option>
                {DOCUMENT_TYPES.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </Field>
            {type === 'other' && (
              <Field
                label="Name"
                required
                error={wrong === 'title' ? 'Name the document.' : undefined}
              >
                <TextInput
                  value={title}
                  maxLength={120}
                  required
                  disabled={saving}
                  onChange={(e) => setTitle(e.target.value)}
                />
              </Field>
            )}
            <Field label="Number">
              <TextInput
                value={number}
                maxLength={100}
                autoComplete="off"
                disabled={saving}
                onChange={(e) => setNumber(e.target.value)}
              />
            </Field>
          </div>
        ) : (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(FORM_ID, 'dates')}>
            <Field label="Issued">
              <TextInput
                type="date"
                value={issued}
                disabled={saving}
                onChange={(e) => setIssued(e.target.value)}
              />
            </Field>
            <Field
              label="Expires"
              hint="Leave it blank if it does not run out."
              error={wrong === 'expires' ? 'It expires before it was issued.' : undefined}
              quickFill={
                <QuickFillChips
                  label="Quick expiry dates"
                  activeValue={expires}
                  disabled={saving}
                  onPick={setExpires}
                  options={[1, 2, 5].map((years) => {
                    const anchor = issued || localIsoDay();
                    const [y = 2000, m = 1, d = 1] = anchor.split('-').map(Number);
                    const next = new Date(Date.UTC(y + years, m - 1, d));
                    // Clamp Feb 29 -> Feb 28 when the target year is not a leap year.
                    if (next.getUTCMonth() !== m - 1) next.setUTCDate(0);
                    return { label: `+${years}y`, value: next.toISOString().slice(0, 10) };
                  })}
                />
              }
            >
              <TextInput
                type="date"
                value={expires}
                disabled={saving}
                onChange={(e) => setExpires(e.target.value)}
              />
            </Field>
            <Field label="Scan or photo" hint="A picture or a PDF.">
              <input
                type="file"
                accept={ATTACHMENT_ACCEPT}
                className={INPUT_CLS}
                disabled={saving}
                onChange={(e) => setScan(e.target.files?.[0] ?? null)}
              />
            </Field>
          </div>
        )}
      </form>
      {prompt}
    </Sheet>
  );
}
