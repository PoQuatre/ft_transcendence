import { cleanup, render } from '@solidjs/testing-library';
import { afterEach, describe, expect, test, vi } from 'vitest';

vi.mock('~/router', () => ({
  paths: { profile: () => '/profile' },
}));

import { setCurrentUser } from '~/lib/auth';

import PilotProfile from './[username]';

const me = {
  id: '1',
  username: 'nexus_viper',
  email: 'nexus@example.com',
  verified: true,
};

const renderFor = (username: string) =>
  render(() => (
    <PilotProfile
      {...({ params: { username } } as unknown as Parameters<
        typeof PilotProfile
      >[0])}
    />
  ));

const ghostStats = {
  user_id: '2',
  username: 'ghost_byte',
  rank: 4,
  matches: 12,
  wins: 3,
  kills: 20,
  destroyed_resources: 40,
  deaths: 10,
  total_xp: 140,
  best_xp: 30,
};

// Stats de ghost_byte ; le reste (amis, historique) répond 404.
function stubBackend() {
  const fetchMock = vi.fn<typeof fetch>(async (input) =>
    input === '/api/users/ghost_byte/stats'
      ? new Response(JSON.stringify(ghostStats), { status: 200 })
      : new Response(null, { status: 404 }),
  );
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

afterEach(() => {
  cleanup();
  setCurrentUser(undefined);
  vi.unstubAllGlobals();
});

describe('<PilotProfile />', () => {
  test("shows another pilot's public file", async () => {
    stubBackend();
    setCurrentUser(me);
    const view = renderFor('ghost_byte');

    expect(
      await view.findByText('[PILOT_FILE // ghost_byte]'),
    ).toBeInTheDocument();
    expect(view.getByRole('heading', { level: 1 })).toHaveTextContent(
      'ghost_byte',
    );
    expect(view.getByText('PUBLIC FILE')).toBeInTheDocument();
    expect(view.queryByText('nexus@example.com')).not.toBeInTheDocument();
    expect(view.getByRole('link', { name: '← MY PROFILE' })).toHaveAttribute(
      'href',
      '/profile',
    );
    expect(await view.findByText('PILOT LEVEL')).toBeInTheDocument();
    expect(view.getByText('#4')).toBeInTheDocument();
    expect(view.getByText('25%')).toBeInTheDocument();
  });

  test('hides the way back for a logged-out visitor', async () => {
    const fetchMock = stubBackend();
    setCurrentUser(null);
    const view = renderFor('ghost_byte');

    expect(
      await view.findByText('[PILOT_FILE // ghost_byte]'),
    ).toBeInTheDocument();
    expect(
      view.queryByRole('link', { name: '← MY PROFILE' }),
    ).not.toBeInTheDocument();
    expect(
      await view.findByText('Log in to see the pilot stats.'),
    ).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
