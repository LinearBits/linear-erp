import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ScanText, UserPlus } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { jobsLink } from '@/lib/navigation/jobsRoute';
import {
  clearApplicantHandoff,
  readApplicantHandoff,
  type ApplicantHandoff,
} from '@/lib/resume/applicantHandoff';
import { applicationLink, newRecordLink } from '../lib/links';
import { CreateApplicantSheet } from '../ui/CreateApplicantSheet';

/**
 * `/erp/recruitment/intake`: where the résumé parser (Linear Jobs) hands a
 * parsed résumé over. The create-applicant form opens on it; filing it opens
 * the new application. With nothing handed over (or after Cancel), the screen
 * points back to the parser and to a blank application.
 */
export default function ApplicantIntakePage() {
  const navigate = useNavigate();
  const [handoff] = useState<ApplicantHandoff | null>(() => readApplicantHandoff());
  const [open, setOpen] = useState(handoff !== null);

  useEffect(() => clearApplicantHandoff(), []);

  return (
    <ErpPage
      icon={UserPlus}
      eyebrow="Recruitment"
      title="Add applicant"
      description="File a résumé from the résumé parser as a new application."
    >
      <EmptyState
        icon={<ScanText />}
        title={handoff ? 'The résumé was not filed' : 'No résumé is waiting'}
        hint="Parse a résumé in Linear Jobs and choose Add as applicant, or start a blank application."
        action={
          <>
            {handoff && (
              <Btn variant="primary" onClick={() => setOpen(true)}>
                Review {handoff.candidateName || 'the applicant'}
              </Btn>
            )}
            <ButtonLink to={jobsLink('resumeParser')}>Open the résumé parser</ButtonLink>
            <ButtonLink to={newRecordLink('applications')}>New application</ButtonLink>
          </>
        }
      />
      {handoff && open && (
        <CreateApplicantSheet
          handoff={handoff}
          onClose={(createdId) => {
            setOpen(false);
            if (createdId) void navigate(applicationLink(createdId), { replace: true });
          }}
        />
      )}
    </ErpPage>
  );
}
