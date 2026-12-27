import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Btn, Notice } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { workflowDesignerPath } from '@erp/components/automationPaths';
import { focusLost } from '@erp/components/focusRescue';
import type { AfterPublish } from './useWorkflowWrites';
import { WHO_APPROVES } from './WaitingVersion';

const Row = ({ children }: { readonly children: ReactNode }) => (
  <div className="border-b border-edge p-2">{children}</div>
);

/**
 * Under the header once another save overtook this one: saving stays off until
 * a reload. Focus that the conflict stranded (Save, Save and test, or the
 * switch, now disabled) moves to the reload.
 */
export function ConflictNotice({
  unsaved,
  onReload,
}: {
  /** Changes here that go away with the reload. */
  readonly unsaved: boolean;
  readonly onReload: () => void;
}) {
  const reloadRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (focusLost() || document.activeElement?.matches(':disabled')) reloadRef.current?.focus();
  }, []);
  return (
    <Row>
      <Notice
        compact
        badge="Conflict"
        badgeTone="warning"
        title="Someone else saved this workflow since you opened it"
        description={`Saving now would overwrite their changes, and publishing would publish them, so both are off. Reload to see their version${
          unsaved ? '; your unsaved changes here are discarded' : ''
        }.`}
        actions={
          <Btn ref={reloadRef} variant="primary" size="xs" onClick={onReload}>
            Reload their version
          </Btn>
        }
      />
    </Row>
  );
}

/** After a publish that did not make the workflow run: why, and the way to make it. */
export function AfterPublishNotice({
  after,
  publishedNumber,
  runs,
  toggling,
  onTurnOn,
  onVersions,
  onDismiss,
}: {
  readonly after: AfterPublish;
  readonly publishedNumber: number;
  /** What of the workflow runs meanwhile, in words. */
  readonly runs: string;
  readonly toggling: boolean;
  readonly onTurnOn: () => void;
  readonly onVersions: () => void;
  readonly onDismiss: () => void;
}) {
  return (
    <Row>
      <div role="status">
        {after === 'turned-off' ? (
          <Notice
            compact
            badge="Turned off"
            badgeTone="warning"
            title={`Version ${publishedNumber} is published, but the workflow is turned off`}
            description="Nothing starts it until you turn it on."
            actions={
              <>
                <Btn variant="primary" size="xs" loading={toggling} onClick={onTurnOn}>
                  Turn it on
                </Btn>
                <Btn variant="quiet" size="xs" disabled={toggling} onClick={onDismiss}>
                  Leave it off
                </Btn>
              </>
            }
          />
        ) : (
          <Notice
            compact
            badge="Not live yet"
            badgeTone="warning"
            title="Your version waits for approval"
            description={`${WHO_APPROVES} ${runs}`}
            actions={
              <>
                <Btn variant="primary" size="xs" onClick={onVersions}>
                  See the version
                </Btn>
                <Btn variant="quiet" size="xs" onClick={onDismiss}>
                  Close
                </Btn>
              </>
            }
          />
        )}
      </div>
    </Row>
  );
}

/** For somebody who may change the workflow and not publish it: who can make their changes run. */
export function NoPublishNotice({ workflowId }: { readonly workflowId: string }) {
  const [shown, setShown] = useState(true);
  if (!shown) return null;
  return (
    <Row>
      <Notice
        compact
        badge="Draft"
        title="Somebody else has to publish your changes"
        description="An administrator can, and so can a person whose role may publish automation rules. Save your draft, then tell them."
        actions={
          <>
            <CopyButton
              value={`${window.location.origin}${workflowDesignerPath(workflowId)}`}
              label="Copy the link to this workflow"
              text="Copy a link for them"
            />
            <Btn variant="quiet" size="xs" onClick={() => setShown(false)}>
              Close
            </Btn>
          </>
        }
      />
    </Row>
  );
}
