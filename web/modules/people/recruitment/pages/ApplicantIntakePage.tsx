import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ScanTextIcon, UserPlusIcon } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import {
  clearApplicantHandoff,
  readApplicantHandoff,
  type ApplicantHandoff,
} from '@/lib/resume/applicantHandoff';
import { applicationLink, newRecordLink, recruitmentPath } from '../lib/links';
import { CreateApplicantSheet } from '../components/CreateApplicantSheet';

/**
 * `/erp/recruitment/intake`: files a stashed applicant intake payload as a new
 * recruitment application, or opens a blank application in ERP Recruitment.
 */
export default function ApplicantIntakePage() {
  const navigate = useNavigate();
  const [handoff] = useState<ApplicantHandoff | null>(() => readApplicantHandoff());
  const [open, setOpen] = useState(handoff !== null);

  useEffect(() => clearApplicantHandoff(), []);

  return (
    <ErpPage
      size="default"
      icon={UserPlusIcon}
      eyebrow="Recruitment"
      title="Add applicant"
      description="File a candidate intake payload as a new recruitment application."
    >
      <EmptyState
        icon={<ScanTextIcon />}
        title={handoff ? 'The applicant intake was not filed' : 'No applicant intake is waiting'}
        hint="Review pending intake details or start a blank application inside ERP Recruitment."
        action={
          <>
            {handoff && (
              <Btn variant="primary" onClick={() => setOpen(true)}>
                Review {handoff.candidateName || 'the applicant'}
              </Btn>
            )}
            <ButtonLink to={newRecordLink('applications')}>New application</ButtonLink>
            <ButtonLink to={recruitmentPath('applications')}>All applications</ButtonLink>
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
