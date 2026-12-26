// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { InterviewSession } from '../lib/data';
import { RoomActions, RoomStatus } from './RoomParts';

const data = vi.hoisted(() => ({
  endInterviewSession: vi.fn(() => Promise.resolve()),
  reopenInterviewSession: vi.fn(() => Promise.resolve()),
  rotateInterviewToken: vi.fn(() => Promise.resolve()),
  setInterviewGuestLink: vi.fn(() => Promise.resolve()),
  updateInterviewSession: vi.fn(() => Promise.resolve()),
}));
vi.mock('../lib/data', () => data);

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const session: InterviewSession = {
  id: 's1',
  title: 'Interview — Ada',
  status: 'active',
  jobApplicationId: '',
  guestToken: 'tok',
  guestLinkEnabled: true,
  guestLinkExpiresAt: '',
  canvasLocked: false,
  canvas: {},
  recommendation: '',
  notes: '',
  questions: 0,
  questionList: [],
  rubric: [],
  createdAt: '',
  updatedAt: '',
  endedAt: '',
};

describe('RoomActions', () => {
  it('asks before rotating the guest link', async () => {
    const onReload = vi.fn();
    render(
      <MemoryRouter>
        <RoomActions session={session} canEdit onReload={onReload} />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Rotate link' }));
    expect(data.rotateInterviewToken).not.toHaveBeenCalled();

    const dialog = screen.getByRole('alertdialog', { name: 'Rotate the guest link?' });
    const confirm = within(dialog).getByRole('button', { name: 'Rotate link' });
    expect(confirm.classList.contains('shared-btn--primary')).toBe(true);
    fireEvent.click(confirm);

    await waitFor(() => expect(data.rotateInterviewToken).toHaveBeenCalledWith('s1'));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    expect(onReload).toHaveBeenCalled();
  });

  it('leaves the link alone when the rotation is cancelled', () => {
    render(
      <MemoryRouter>
        <RoomActions session={session} canEdit onReload={() => undefined} />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Rotate link' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));

    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(data.rotateInterviewToken).not.toHaveBeenCalled();
  });

  it('keeps focus on the button that is saving while the other actions wait', async () => {
    let finish: () => void = () => undefined;
    data.endInterviewSession.mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    render(
      <MemoryRouter>
        <RoomActions session={session} canEdit onReload={() => undefined} />
      </MemoryRouter>,
    );
    const end = screen.getByRole('button', { name: 'End interview' });
    end.focus();
    fireEvent.click(end);

    await waitFor(() => expect(end.getAttribute('aria-disabled')).toBe('true'));
    expect((end as HTMLButtonElement).disabled).toBe(false);
    expect(document.activeElement).toBe(end);
    expect(
      (screen.getByRole('button', { name: 'Lock canvas' }) as HTMLButtonElement).disabled,
    ).toBe(true);

    finish();
    await waitFor(() => expect(end.getAttribute('aria-disabled')).toBeNull());
  });

  it('links back to every interview', () => {
    render(
      <MemoryRouter>
        <RoomActions session={session} canEdit={false} onReload={() => undefined} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'All interviews' }).getAttribute('href')).toMatch(
      /\/recruitment\/interviews$/,
    );
  });
});

describe('RoomStatus', () => {
  it('names who is in the room and the realtime state', () => {
    render(
      <RoomStatus
        session={session}
        socket="offline"
        peers={[
          { id: '1', name: 'Ada' },
          { id: '2', name: 'Bo' },
        ]}
      />,
    );
    const status = screen.getByRole('status');
    expect(within(status).getByText('Snapshot mode')).toBeTruthy();
    expect(within(status).getByText('2 in room (Ada and Bo)')).toBeTruthy();
  });

  it('waits for the candidate while the room is empty', () => {
    render(<RoomStatus session={session} socket="connected" peers={[]} />);
    expect(screen.getByText('Realtime synced')).toBeTruthy();
    expect(screen.getByText('Waiting for candidate')).toBeTruthy();
  });
});
