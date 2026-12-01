import { cleanup, render, within } from '@solidjs/testing-library';
import { afterEach, describe, expect, test, vi } from 'vitest';

const navigate = vi.fn<(to: string, options?: object) => void>();
vi.mock('@solidjs/router', () => ({ useNavigate: () => navigate }));
vi.mock('~/router', () => ({
  paths: {
    login: () => '/login',
    settings: () => '/settings',
    profile: (username?: string) =>
      username ? `/profile/${encodeURIComponent(username)}` : '/profile',
  },
}));

import { setCurrentUser } from '~/lib/auth';

import Profile from './index';

const me = {
  id: '1',
  username: 'nexus_viper',
  email: 'nexus@example.com',
  verified: true,
};

afterEach(() => {
  cleanup();
  navigate.mockReset();
  setCurrentUser(undefined);
  vi.unstubAllGlobals();
});

describe('<Profile />', () => {
  test('redirects a logged-out visitor to the login form', async () => {
    const fetchMock = vi.fn<typeof fetch>();
    vi.stubGlobal('fetch', fetchMock);
    setCurrentUser(null);
    const view = render(() => <Profile />);

    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith('/login', { replace: true }),
    );
    expect(view.queryByText(/PILOT_FILE/)).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  test('waits for the session before rendering or redirecting', () => {
    setCurrentUser(undefined);
    const view = render(() => <Profile />);

    expect(view.getByText('VERIFYING UPLINK…')).toBeInTheDocument();
    expect(navigate).not.toHaveBeenCalled();
  });

  test('shows the pilot identity, stats and friends', async () => {
    const friends = {
      relations: [{ friend_id: 'a', username: 'ghost_byte' }],
      total_pages: 1,
      current_page: 1,
    };
    const stats = {
      user_id: '1',
      username: 'nexus_viper',
      rank: 2,
      matches: 8,
      wins: 2,
      kills: 3981,
      destroyed_resources: 15_230,
      deaths: 1990,
      total_xp: 35_135,
      best_xp: 9000,
    };
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>(
        async (input) =>
          new Response(
            JSON.stringify(
              input === '/api/users/nexus_viper/stats' ? stats : friends,
            ),
            { status: 200 },
          ),
      ),
    );
    setCurrentUser(me);
    const view = render(() => <Profile />);

    expect(
      await view.findByText('[PILOT_FILE // nexus_viper]'),
    ).toBeInTheDocument();
    expect(view.getByText('nexus@example.com')).toBeInTheDocument();
    expect(view.getByText('✓ EMAIL VERIFIED')).toBeInTheDocument();
    expect(view.getByText('ONLINE')).toBeInTheDocument();
    expect(
      view.queryByRole('link', { name: 'EDIT PROFILE' }),
    ).not.toBeInTheDocument();
    expect(
      await view.findByRole('link', { name: 'ghost_byte' }),
    ).toHaveAttribute('href', '/profile/ghost_byte');
    expect(await view.findByText('PILOT LEVEL')).toBeInTheDocument();
    expect(view.getByText('LEVEL PROGRESS')).toBeInTheDocument();
    // Règles du leaderboard : 3 981 kills × 5 + 15 230 formes = 35 135 XP,
    // soit le niveau 19 (32 400 XP), à 965 XP du niveau 20 (36 100 XP).
    expect(view.getByText('35,135')).toBeInTheDocument();
    expect(view.getByText('◇ LVL 19')).toBeInTheDocument();
    expect(view.getByText('965 XP TO LVL 20')).toBeInTheDocument();
    // 8 matchs dont 2 gagnés, 3 981 kills pour 1 990 morts, 2e au classement.
    expect(view.getByText('25%')).toBeInTheDocument();
    expect(view.getByText('2.00')).toBeInTheDocument();
    expect(view.getByText('#2')).toBeInTheDocument();
    // Seul le classé ELO reste à venir.
    expect(view.getAllByText('COMING SOON')).toHaveLength(1);
    expect(view.queryByText('CURRENT ELO')).not.toBeInTheDocument();
    expect(view.getByRole('progressbar')).toBeInTheDocument();
  });

  test('asks an unverified pilot to verify their email', async () => {
    // /api/auth/me répond, seules les routes d'amis refusent le compte.
    const unverified = { ...me, verified: false };
    vi.stubGlobal(
      'fetch',
      vi.fn<typeof fetch>(async (input) => {
        await new Promise((resolve) => setTimeout(resolve, 0));
        return input === '/api/auth/me'
          ? new Response(JSON.stringify(unverified), { status: 200 })
          : new Response(
              JSON.stringify({ message: 'you need to verify your mail' }),
              { status: 403 },
            );
      }),
    );
    setCurrentUser(unverified);
    const view = render(() => <Profile />);

    const friends = within(
      await view.findByRole('region', { name: 'Friends' }),
    );
    await friends.findByText('Email not verified');
    expect(friends.getByRole('link', { name: 'settings' })).toHaveAttribute(
      'href',
      '/settings',
    );
    expect(
      view.getByRole('link', { name: '! EMAIL NOT VERIFIED' }),
    ).toHaveAttribute('href', '/settings');
    // Le 403 relit la session : la liste ne doit pas repartir en boucle.
    await new Promise((resolve) => setTimeout(resolve, 100));
    const friendsCalls = vi
      .mocked(fetch)
      .mock.calls.filter(
        ([url]) =>
          typeof url === 'string' && url.startsWith('/api/friends/list'),
      );
    // Une fois pour le panneau Friends, une fois pour l'historique des parties.
    expect(friendsCalls).toHaveLength(2);
  });
});
