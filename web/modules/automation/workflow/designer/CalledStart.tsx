import { useState } from 'react';
import { KeyRoundIcon } from 'lucide-react';
import { Btn, chromeText, cn, Hint, Label, useToast } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useErpCan } from '@erp/hooks/useErpSession';
import { stepOutputs } from '../lib/stepValues';
import { callAddress, errorMessage, issueCallSecret } from '../lib/workflowApi';

/** A workflow another system can call: it has an address once it is stored. */
export interface CalledWorkflow {
  readonly workflowId: string;
  readonly unsaved: boolean;
  /** Saves what is not saved; false when that was refused, which the page says itself. */
  readonly saved: () => Promise<boolean>;
}

/** A call as a developer can try it from a terminal. */
const exampleCall = (address: string): string =>
  [
    `secret='the signing secret'`,
    `time=$(date +%s)`,
    `body='{"order_id":"1001"}'`,
    `sign=$(printf '%s.%s' "$time" "$body" | openssl dgst -sha256 -hmac "$secret" | sed 's/^.* //')`,
    `curl -X POST '${address}' \\`,
    `  -H 'Content-Type: application/json' \\`,
    `  -H "X-Webhook-Timestamp: $time" \\`,
    `  -H "X-Hub-Signature-256: sha256=$sign" \\`,
    `  -d "$body"`,
  ].join('\n');

function ToCopy({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1">
      <Label className="shared-field__label">{label}</Label>
      <span className="flex items-start gap-1">
        <code dir="ltr" className={cn(chromeText.xs, 'min-w-0 flex-1 wrap-anywhere text-ink')}>
          {value}
        </code>
        <CopyButton value={value} label={`Copy: ${label}`} />
      </span>
    </div>
  );
}

function SigningSecret({ workflowId, unsaved, saved }: CalledWorkflow) {
  const toast = useToast();
  const mayMake = useErpCan()('workflows:manage');
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [secret, setSecret] = useState('');
  const verb = unsaved ? 'Save and make' : 'Make';

  const make = async () => {
    setBusy(true);
    try {
      if (await saved()) setSecret(await issueCallSecret(workflowId));
    } catch (err) {
      toast.push(errorMessage(err, 'Could not make a signing secret.'), 'error');
    } finally {
      setBusy(false);
      setAsking(false);
    }
  };

  if (!mayMake)
    return (
      <Hint>
        Every call is signed with a secret. Somebody who may manage workflows makes it here.
      </Hint>
    );
  return (
    <>
      {secret ? (
        <div role="status" className="flex flex-col gap-1">
          <ToCopy label="Signing secret" value={secret} />
          <Hint>Copy it now: it is not shown again.</Hint>
        </div>
      ) : (
        <Hint>
          Every call is signed with a secret, so that nobody else can start the workflow. It is
          shown once, when it is made.
        </Hint>
      )}
      <Btn
        variant="ghost"
        className="w-fit"
        icon={<KeyRoundIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => setAsking(true)}
      >
        {verb} a {secret ? 'new ' : ''}signing secret…
      </Btn>
      <ConfirmDialog
        open={asking}
        title="Make a signing secret?"
        body="One made before stops working at once: a system that still signs with it can no longer start this workflow."
        confirmLabel={`${verb} it`}
        busyLabel="Making it…"
        tone="primary"
        busy={busy}
        onConfirm={() => void make()}
        onClose={() => setAsking(false)}
      />
    </>
  );
}

/** What another system needs to start the workflow: the address it calls and the secret it signs with. */
export function CalledStart({
  stepId,
  ...called
}: CalledWorkflow & {
  /** The start itself, which later steps read the data from. */
  readonly stepId: string;
}) {
  const address = callAddress(called.workflowId);
  return (
    <>
      <ToCopy label="Address it calls" value={address} />
      <SigningSecret {...called} />
      <details className={cn(chromeText.xs, 'text-ink3')}>
        <summary className="cursor-pointer">For developers</summary>
        <div className="mt-1 flex flex-col gap-2">
          <p className="m-0">
            Send the data as JSON with POST. X-Webhook-Timestamp is the time in seconds since 1970;
            X-Hub-Signature-256 is “sha256=” and the hexadecimal HMAC-SHA256 of that time, a full
            stop and the body. A call older than five minutes is refused.
          </p>
          <CopyButton
            value={exampleCall(address)}
            text="Copy an example for the terminal"
            className="w-fit"
          />
          <p className="m-0">
            A later step reads a field of the data as{' '}
            <code dir="ltr" className="wrap-anywhere">
              {stepOutputs(stepId, 'body.order_id')}
            </code>
          </p>
        </div>
      </details>
    </>
  );
}
