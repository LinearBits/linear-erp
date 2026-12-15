import { useEffect, useState } from 'react';
import { BriefcaseBusiness, CalendarClock, Inbox, Send } from 'lucide-react';
import { jobsLink } from '@/lib/navigation/jobsRoute';
import { getJobsSummary, type JobsSummary } from '@/platform/api/jobsSummaryApi';
import { formatCount } from '@erp/kit/format';
import { ErpHomePulse, ErpHomePulseCard } from './ErpHomePulse';

function interviewWhen(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  });
}

/**
 * The viewer's job search on the ERP home: active applications, the next
 * interview and unread Jobs mail, each a link into `/jobs`. Renders nothing
 * until the tracker answers, and nothing at all when it cannot be read.
 */
export default function ErpHomeCareerTile() {
  const [summary, setSummary] = useState<JobsSummary | null>(null);

  useEffect(() => {
    let alive = true;
    getJobsSummary().then(
      (value) => {
        if (alive) setSummary(value);
      },
      () => undefined,
    );
    return () => {
      alive = false;
    };
  }, []);

  if (!summary) return null;
  const active = summary.applied + summary.interviewing + summary.offer;
  const tiles = [
    {
      label: 'Active applications',
      value: active > 0 ? formatCount(active) : 'No active applications',
      hint: summary.saved
        ? `${formatCount(summary.saved)} saved`
        : active > 0
          ? 'Applied, interviewing or offer'
          : undefined,
      href: jobsLink('pipeline'),
      icon: Send,
    },
    {
      label: 'Next interview',
      value: summary.nextInterview
        ? interviewWhen(summary.nextInterview.startsAt)
        : 'None scheduled',
      hint: summary.nextInterview?.title,
      href: jobsLink('interviews'),
      icon: CalendarClock,
    },
    {
      label: 'Unread',
      value: summary.unread > 0 ? formatCount(summary.unread) : 'You’re caught up',
      hint: summary.unread > 0 ? 'Updates, replies and messages' : undefined,
      href: jobsLink('inbox'),
      icon: Inbox,
    },
  ];
  return (
    <ErpHomePulse
      id="erp-home-career"
      title="Career"
      category="Career"
      icon={BriefcaseBusiness}
      href={jobsLink('home')}
      action="Open Jobs"
    >
      {tiles.map((tile) => (
        <ErpHomePulseCard key={tile.label} {...tile} />
      ))}
    </ErpHomePulse>
  );
}
