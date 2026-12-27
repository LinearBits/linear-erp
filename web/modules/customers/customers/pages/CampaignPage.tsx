import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  BookmarkPlusIcon,
  CopyPlusIcon,
  MailCheckIcon,
  MegaphoneIcon,
  PencilIcon,
  SendIcon,
  TriangleAlertIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import type { ErpRecord } from '@erp/kit/entity';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useTextTemplates } from '@erp/components/templates/useTextTemplates';
import { CampaignLinks } from '../components/CampaignLinks';
import { CampaignMail } from '../components/CampaignMail';
import { CampaignPeople } from '../components/CampaignPeople';
import { CampaignReach } from '../components/CampaignReach';
import { campaignsSurface } from '../surfaces/campaignsSurface';
import {
  CAMPAIGN_CATEGORIES,
  CAMPAIGN_PARTS,
  CAMPAIGN_TEMPLATES,
  CAMPAIGN_VARIABLES,
} from '../lib/campaignTemplates';
import {
  copyCampaign,
  fetchPreview,
  fetchProgress,
  moveCampaign,
  previewKey,
  progressKey,
  sendCampaignTest,
  shareOf,
  type CampaignProgress,
} from '../lib/campaigns';
import { text } from '../lib/customer360';

const LIST = erpModulePath('customers', 'campaigns');
const errorText = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;
const REFRESH_MS = 20_000;
const CHIP = { sending: 'accent', sent: 'good', stopped: 'bad' } as const;
const STATUS = campaignsSurface.fields.find((f) => f.key === 'status')?.options ?? [];

/** `/erp/customers/campaign?id=…`: one mail, who gets it and how far it got. */
export default function CampaignPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  const campaign = useErpResource(id ? `entity:CustomerCampaign:record:${id}` : null, (signal) =>
    getEntity('CustomerCampaign', id, signal),
  );
  if (campaign.data) return <CampaignScreen key={id} id={id} row={campaign.data} />;
  return (
    <ErpPage size="default" icon={MegaphoneIcon} eyebrow="Customers" title="Email campaign">
      {!id || campaign.errorStatus === 404 ? (
        <EmptyState
          icon={<MegaphoneIcon />}
          title={id ? 'This campaign was not found' : 'No campaign chosen'}
          hint="Open one from the list of campaigns."
          action={<ButtonLink to={LIST}>All campaigns</ButtonLink>}
        />
      ) : campaign.error ? (
        <LoadFailed
          title="Could not load this campaign."
          error={campaign.error}
          onRetry={campaign.reload}
        />
      ) : (
        <Skeleton ariaLabel="Loading the campaign" className="h-64" />
      )}
    </ErpPage>
  );
}

function CampaignScreen({ id, row }: { readonly id: string; readonly row: ErpRecord }) {
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const [busy, setBusy] = useState('');
  const [asking, setAsking] = useState<'startCampaign' | 'stopCampaign' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const draft = text(row['status']) === 'draft';
  const segmentId = text(row['segment_id']);
  const preview = useErpResource(draft ? previewKey(segmentId) : null, (signal) =>
    fetchPreview(segmentId, signal),
  );
  const progress = useErpResource(draft ? null : progressKey(id), (signal) =>
    fetchProgress(id, signal),
  );
  const status = progress.data?.status ?? text(row['status']);
  const { reload } = progress;
  const sending = status === 'sending';
  useEffect(() => {
    if (!sending) return undefined;
    const timer = setInterval(reload, REFRESH_MS);
    return () => clearInterval(timer);
  }, [sending, reload]);

  const mayEdit = can('customercampaign:edit');
  const maySend = can('customercampaign:publish');
  const templates = useTextTemplates({
    surface: 'customer-campaign',
    builtIn: CAMPAIGN_TEMPLATES,
    parts: CAMPAIGN_PARTS,
    categories: CAMPAIGN_CATEGORIES,
    variables: CAMPAIGN_VARIABLES,
  });
  const missing = missingPart(row);
  const ready = preview.data?.mail_ready === true && !missing;
  const willGet = preview.data?.will_get ?? 0;

  const run = async (name: string, work: () => Promise<string>) => {
    setBusy(name);
    setError(null);
    try {
      const done = await work();
      if (done) toast.push(done, 'success');
    } catch (err) {
      setError(errorText(err, 'That did not work. Try again.'));
    } finally {
      setBusy('');
      setAsking(null);
    }
  };
  const move = (step: 'startCampaign' | 'stopCampaign') =>
    run(step, async () => {
      const now = await moveCampaign(step, id);
      return step === 'startCampaign'
        ? `The campaign goes to ${countOf(now.people.waiting ?? 0, 'person', 'people')}`
        : 'The campaign was stopped';
    });

  return (
    <ErpPage
      size="default"
      icon={MegaphoneIcon}
      eyebrow="Email campaign"
      title={text(row['name']) || 'Campaign'}
      actions={
        <>
          {text(row['message']) && can('customercampaign:create') && (
            <Btn
              variant="quiet"
              icon={<BookmarkPlusIcon className="size-3.5" />}
              onClick={() =>
                templates.saveAs(
                  Object.fromEntries(CAMPAIGN_PARTS.map(({ key }) => [key, text(row[key])])),
                  { title: text(row['name']) },
                )
              }
            >
              Save as template
            </Btn>
          )}
          {draft && mayEdit && (
            <ButtonLink
              variant="quiet"
              to={`${LIST}?record=${encodeURIComponent(id)}`}
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit
            </ButtonLink>
          )}
          {draft && mayEdit && (
            <Btn
              loading={busy === 'test'}
              disabled={!ready || busy !== ''}
              icon={<MailCheckIcon className="size-3.5" />}
              onClick={() =>
                void run(
                  'test',
                  async () => `A test mail is on its way to ${await sendCampaignTest(id)}`,
                )
              }
            >
              Send me a test
            </Btn>
          )}
          {draft && maySend && (
            <Btn
              variant="primary"
              disabled={!ready || willGet === 0 || busy !== ''}
              icon={<SendIcon className="size-3.5" />}
              onClick={() => setAsking('startCampaign')}
            >
              Send it
            </Btn>
          )}
          {!draft && can('customercampaign:create') && (
            <Btn
              loading={busy === 'copy'}
              disabled={busy !== ''}
              icon={<CopyPlusIcon className="size-3.5" />}
              onClick={() =>
                void run('copy', async () => {
                  const copy = await copyCampaign(row);
                  void navigate(
                    `${erpModulePath('customers', 'campaign')}?id=${encodeURIComponent(copy)}`,
                  );
                  return 'A new draft with the same words';
                })
              }
            >
              Use it again
            </Btn>
          )}
          {sending && maySend && (
            <Btn variant="danger" disabled={busy !== ''} onClick={() => setAsking('stopCampaign')}>
              Stop it
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        {error && <ErpFormError>{error}</ErpFormError>}
        <RecordAutomationBar
          entity="CustomerCampaign"
          recordId={id}
          recordLabel={text(row['name'])}
          record={row}
        />
        {draft ? (
          <CampaignReach segmentId={segmentId} missing={missing} preview={preview} />
        ) : (
          <Progress progress={progress} />
        )}
        <CampaignMail
          id={id}
          row={row}
          chip={
            <Chip tone={CHIP[status as keyof typeof CHIP] ?? 'muted'}>
              {STATUS.find((s) => s.value === status)?.label ?? status}
            </Chip>
          }
        />
        {progress.data?.counted && (
          <CampaignLinks links={progress.data.links} sent={progress.data.people.sent ?? 0} />
        )}
        {!draft && can('customers:view') && (
          <CampaignPeople campaignId={id} counted={progress.data?.counted === true} />
        )}
      </ErpStack>
      <ConfirmDialog
        open={asking === 'startCampaign'}
        title={`Send it to ${countOf(willGet, 'person', 'people')}?`}
        body="Each of them gets one email. The segment is worked out again first, so the number can change a little. You can stop it, but not take back what already left."
        confirmLabel="Send it"
        busy={busy === 'startCampaign'}
        onConfirm={() => void move('startCampaign')}
        onClose={() => setAsking(null)}
      />
      <ConfirmDialog
        open={asking === 'stopCampaign'}
        title="Stop this campaign?"
        body="Nobody else gets it. It cannot be started again, but you can use its words in a new one."
        confirmLabel="Stop it"
        tone="danger"
        busy={busy === 'stopCampaign'}
        onConfirm={() => void move('stopCampaign')}
        onClose={() => setAsking(null)}
      />
      {templates.editor}
    </ErpPage>
  );
}

/** What the draft still needs before it can go out. */
function missingPart(row: ErpRecord): string {
  if (!text(row['segment_id'])) return 'Choose the segment that gets it.';
  if (!text(row['subject'])) return 'Write the subject.';
  if (!text(row['message'])) return 'Write the message.';
  if (Boolean(text(row['button_label'])) !== Boolean(text(row['button_url'])))
    return 'A button needs both its text and its web address.';
  return '';
}

function Progress({
  progress,
}: {
  readonly progress: ReturnType<typeof useErpResource<CampaignProgress>>;
}) {
  const { data } = progress;
  if (!data)
    return progress.error ? (
      <LoadFailed
        title="Could not load how far it got."
        error={progress.error}
        onRetry={progress.reload}
      />
    ) : (
      <Skeleton ariaLabel="Loading how far it got" className="h-24" />
    );
  const { people } = data;
  const sent = people.sent ?? 0;
  return (
    <>
      {data.waiting_for && (
        <p
          role="status"
          className={cn(
            chromeText.sm,
            'm-0 flex items-start gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2 text-warn',
          )}
        >
          <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          <span>{data.waiting_for}</span>
        </p>
      )}
      <KpiStrip label="How far it got">
        <StatTile label="Sent" value={formatCount(sent)} />
        <StatTile
          label="Still to go"
          value={formatCount((people.waiting ?? 0) + (people.queued ?? 0))}
        />
        <StatTile
          label="Not delivered"
          value={formatCount((people.failed ?? 0) + (people.skipped ?? 0))}
          hint="Failed or left out"
        />
        <StatTile
          label="Stopped your emails"
          value={formatCount(data.unsubscribed)}
          hint="By the link in this one"
        />
        {data.counted && (
          <>
            <StatTile
              label="Opened"
              value={formatCount(data.opened)}
              hint={`About ${formatPercent(shareOf(data.opened, sent), 0)} of those sent. A rough count.`}
            />
            <StatTile
              label="Followed a link"
              value={formatCount(data.clicked)}
              hint={`${formatPercent(shareOf(data.clicked, sent), 0)} of those sent`}
            />
          </>
        )}
      </KpiStrip>
    </>
  );
}
