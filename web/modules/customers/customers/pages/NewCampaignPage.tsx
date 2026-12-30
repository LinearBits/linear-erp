import { useMemo, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { MegaphoneIcon, PenLineIcon, SaveIcon } from 'lucide-react';
import { TemplateGallery } from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { createEntity } from '@erp-platform/api/client';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { blankProblem } from '@erp/components/templates/textTemplate';
import { OWN_TEMPLATES_NOTE, TextTemplateSheet } from '@erp/components/templates/TextTemplateSheet';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { useTextTemplates, type TextTemplate } from '@erp/components/templates/useTextTemplates';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { CampaignDraftPreview } from '../components/CampaignDraftPreview';
import { CampaignReach } from '../components/CampaignReach';
import {
  CAMPAIGN_CATEGORIES,
  CAMPAIGN_PARTS,
  CAMPAIGN_TEMPLATES,
  CAMPAIGN_VARIABLES,
  campaignMessage,
  campaignName,
} from '../lib/campaignTemplates';
import { fetchPreview, previewKey, refreshCampaigns } from '../lib/campaigns';

const EMPTY = { subject: '', message: '', button_label: '', button_url: '' };
type Words = typeof EMPTY;

function buttonProblem({ button_label, button_url }: Words): string | null {
  const address = button_url.trim();
  if (Boolean(button_label.trim()) !== Boolean(address))
    return 'A button needs both its text and its web address.';
  if (!address) return null;
  const parsed = URL.canParse(address) ? new URL(address) : null;
  if (
    !parsed ||
    parsed.protocol !== 'https:' ||
    parsed.username ||
    parsed.password ||
    new TextEncoder().encode(address).length > 2000 ||
    !/^https:\/\//i.test(address) ||
    /[\s<>"\\`]/.test(address)
  )
    return 'Enter an HTTPS web address without credentials.';
  return null;
}

/**
 * `/erp/customers/campaign-new`: pick a message, fill in its blanks, choose who
 * gets it and keep a draft. Nothing is sent here; the draft's own page tests
 * and sends it. `?segment=<id>` starts with that segment.
 */
export default function NewCampaignPage() {
  const navigate = useNavigate();
  const can = useErpCan();
  const canCreate = can('customercampaign:create');
  const saving = useRef(false);
  const toast = useToast();
  const { facts, currency } = useTemplateFacts();
  const [segmentParam] = useQueryParam('segment', '');
  const [writing, setWriting] = useState(false);
  const [picked, setPicked] = useState<TextTemplate | true | null>(null);
  const [name, setName] = useState('');
  const [segment, setSegment] = useState(segmentParam);
  const [words, setWords] = useState<Words>(EMPTY);
  const [counts, setCounts] = useState(true);
  const [sampleName, setSampleName] = useState('Mona');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const audience = useReviewResource(
    writing && segment && canCreate && can('customercampaign:view') ? previewKey(segment) : null,
    (signal) => fetchPreview(segment, signal),
  );
  const templates = useTextTemplates({
    surface: 'customer-campaign',
    builtIn: CAMPAIGN_TEMPLATES,
    parts: CAMPAIGN_PARTS,
    categories: CAMPAIGN_CATEGORIES,
    variables: CAMPAIGN_VARIABLES,
    known: facts,
  });
  const written = Object.values(words).some((text) => text.trim() !== '');
  useUnsavedChanges(written || name.trim() !== '' || segment !== segmentParam || !counts);
  const change = (patch: Partial<Words>) => {
    setWords((now) => ({ ...now, ...patch }));
    setError(null);
  };
  const buttonError = buttonProblem(words);
  const problem = useMemo(
    () => blankProblem(words.subject, words.message, words.button_label, words.button_url),
    [words],
  );

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!canCreate || busy || saving.current) return;
    if (problem || buttonError) {
      setError(problem ?? buttonError);
      return;
    }
    saving.current = true;
    setBusy(true);
    setError(null);
    try {
      const made = await createEntity('CustomerCampaign', {
        name: name.trim() || campaignName('Campaign'),
        ...(segment ? { segment_id: segment } : {}),
        subject: words.subject.trim(),
        message: campaignMessage(words.message),
        button_label: words.button_label.trim(),
        button_url: words.button_url.trim(),
        track_engagement: counts,
      });
      refreshCampaigns();
      toast.push('Draft saved. Send yourself a test before it goes out.', 'success');
      void navigate(
        `${erpModulePath('customers', 'campaign')}?id=${encodeURIComponent(String(made.id))}`,
      );
    } catch (err) {
      saving.current = false;
      setError(err instanceof Error && err.message ? err.message : 'Could not save the draft.');
      setBusy(false);
    }
  };

  if (!canCreate)
    return (
      <ErpPage title="New campaign" icon={MegaphoneIcon}>
        <ErpFormError>Campaign creation access is required.</ErpFormError>
      </ErpPage>
    );

  const sheet = (
    <TextTemplateSheet
      open={picked !== null}
      onClose={() => setPicked(null)}
      first={picked === true || picked === null ? undefined : picked}
      templates={templates}
      parts={CAMPAIGN_PARTS}
      title="Campaign messages"
      facts={facts}
      factsLabel="From your company"
      currency={currency}
      current={words}
      useLabel="Use this message"
      onUse={(next, template) => {
        change({ ...next, message: campaignMessage(next['message'] ?? '') });
        setWriting(true);
        if (template) setName((now) => now.trim() || campaignName(template.title));
      }}
    />
  );

  return (
    <ErpPage
      size="default"
      icon={MegaphoneIcon}
      eyebrow="Email campaign"
      title="New campaign"
      description={
        writing
          ? 'Write the message and choose who gets it. You keep a draft; nothing is sent yet.'
          : 'Pick a message to start from. You can change every word.'
      }
    >
      {writing ? (
        <form noValidate inert={busy} onSubmit={(event) => void save(event)}>
          <ErpStack>
            {error && <ErpFormError>{error}</ErpFormError>}
            <ErpColumns from="lg" align="start">
              <ErpStack>
                <ErpSection title="Who gets it" padded bodyClassName="flex flex-col gap-3">
                  <Field label="Name" hint="Only you see this.">
                    <TextInput
                      value={name}
                      maxLength={200}
                      autoComplete="off"
                      placeholder={campaignName('Spring offers')}
                      onChange={(event) => setName(event.target.value)}
                    />
                  </Field>
                  <Field
                    label="Segment"
                    hint="Those who did not agree to offers are left out. You can choose it later."
                  >
                    <RefPicker
                      name="segment_id"
                      label="Segment"
                      entity="CustomerSegment"
                      value={segment}
                      onChange={setSegment}
                    />
                  </Field>
                </ErpSection>
                {segment && can('customercampaign:view') && (
                  <CampaignReach segmentId={segment} missing="" preview={audience} />
                )}
                <ErpSection
                  title="The message"
                  padded
                  bodyClassName="flex flex-col gap-3"
                  actions={
                    <>
                      {written && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          onClick={() => templates.saveAs(words, { title: name.trim() })}
                        >
                          Save as template
                        </Btn>
                      )}
                      <Btn size="xs" variant="ghost" onClick={() => setPicked(true)}>
                        Other messages
                      </Btn>
                    </>
                  }
                >
                  <Field label="Subject">
                    <TextInput
                      value={words.subject}
                      maxLength={200}
                      autoComplete="off"
                      placeholder="{name}, 20% off until Friday"
                      onChange={(event) => change({ subject: event.target.value })}
                    />
                  </Field>
                  <Field
                    label="Message"
                    hint="{name} becomes the customer’s name. Marks: **bold**, *italic*, # Heading, - list, 1. numbered list, [words](https://address). Leave an empty line between paragraphs."
                  >
                    <TextArea
                      rows={14}
                      value={words.message}
                      maxLength={10_000}
                      placeholder={
                        'Hello {name},\n\nTell them one thing and why it matters to them.'
                      }
                      onChange={(event) => change({ message: event.target.value })}
                    />
                  </Field>
                  <div className="grid gap-3 @md:grid-cols-2">
                    <Field label="Button" hint="Leave both empty for no button.">
                      <TextInput
                        value={words.button_label}
                        maxLength={60}
                        autoComplete="off"
                        placeholder="See the offers"
                        onChange={(event) => change({ button_label: event.target.value })}
                      />
                    </Field>
                    <Field
                      label="Where the button goes"
                      error={buttonError && !error ? buttonError : undefined}
                    >
                      <TextInput
                        type="url"
                        inputMode="url"
                        value={words.button_url}
                        autoComplete="off"
                        placeholder="https://example.com/offers"
                        onChange={(event) => change({ button_url: event.target.value })}
                      />
                    </Field>
                  </div>
                  <ErpSwitch
                    label="Count opens and clicks"
                    checked={counts}
                    onChange={setCounts}
                    className="self-start"
                  />
                </ErpSection>
              </ErpStack>
              <ErpSection
                title="Preview"
                description="The saved draft shows the exact email."
                padded
              >
                <Field label="Example customer name" hint="For this preview only.">
                  <TextInput
                    value={sampleName}
                    maxLength={120}
                    onChange={(event) => setSampleName(event.target.value)}
                  />
                </Field>
                <CampaignDraftPreview
                  sampleName={sampleName.trim() || 'Mona'}
                  company={facts['company'] ?? ''}
                  subject={words.subject}
                  message={words.message}
                  buttonLabel={words.button_label}
                />
              </ErpSection>
            </ErpColumns>
            <div className="flex flex-wrap items-center justify-end gap-2">
              {problem && !error && (
                <p className={cn(chromeText.xs, 'm-0 me-auto text-warn')}>{problem}</p>
              )}
              <Btn
                type="submit"
                variant="primary"
                loading={busy}
                icon={<SaveIcon className="size-3.5" />}
              >
                Save draft
              </Btn>
            </div>
          </ErpStack>
        </form>
      ) : (
        <ErpStack>
          <div className="flex flex-wrap items-center gap-3">
            <Btn icon={<PenLineIcon className="size-3.5" />} onClick={() => setWriting(true)}>
              Start with an empty message
            </Btn>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{OWN_TEMPLATES_NOTE}</p>
          </div>
          <TemplateGallery
            {...templates.gallery}
            headingLevel={2}
            createLabel="New template"
            onPick={setPicked}
          />
        </ErpStack>
      )}
      {sheet}
      {templates.editor}
    </ErpPage>
  );
}
