import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@solidjs/testing-library';
import { afterEach, describe, expect, test, vi } from 'vitest';

import { setCurrentUser } from '~/lib/auth';
import { pilotXp } from '~/lib/level';

import Leaderboard from './leaderboard';

// Les 8 pilotes de la maquette, dans l'ordre du backend (XP, puis kills).
const PILOTS = [
  { name: 'NEOVIM', kills: 4268, shapes: 18420, wins: 30, matches: 60 },
  { name: 'KAIROS', kills: 3754, shapes: 16980, wins: 12, matches: 48 },
  { name: 'V3X_PILOT', kills: 3981, shapes: 15230, wins: 20, matches: 40 },
  { name: 'NULLBYTE', kills: 3412, shapes: 12750, wins: 5, matches: 50 },
  { name: 'ION_RIDER', kills: 3098, shapes: 14110, wins: 9, matches: 30 },
  { name: 'GHOSTWIRE', kills: 2604, shapes: 13870, wins: 3, matches: 20 },
  { name: 'CHROMA', kills: 2856, shapes: 11340, wins: 2, matches: 25 },
  { name: 'VSCODE', kills: 2317, shapes: 9560, wins: 1, matches: 10 },
].map((pilot, index) => ({
  user_id: `id-${pilot.name}`,
  username: pilot.name,
  rank: index + 1,
  matches: pilot.matches,
  wins: pilot.wins,
  kills: pilot.kills,
  destroyed_resources: pilot.shapes,
  deaths: pilot.matches * 2,
  total_xp: pilotXp(pilot),
  best_xp: 1240,
}));

const me = { id: 'id-V3X_PILOT', username: 'V3X_PILOT', email: 'v3x@x.io' };

function stubLeaderboard(players = PILOTS) {
  const fetchMock = vi.fn<typeof fetch>(async () =>
    Response.json({
      players,
      total: players.length,
      limit: 100,
      offset: 0,
    }),
  );
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

async function renderLoaded() {
  setCurrentUser(me);
  const view = render(() => <Leaderboard />);
  await view.findByRole('rowheader', { name: 'NEOVIM' });
  return view;
}

afterEach(() => {
  cleanup();
  setCurrentUser(undefined);
  vi.unstubAllGlobals();
});

describe('<Leaderboard />', () => {
  test('ranks pilots by XP, worth 5 per kill and 1 per shape destroyed', async () => {
    const fetchMock = stubLeaderboard();
    const { getByRole, getAllByRole } = await renderLoaded();

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/leaderboard?limit=100&offset=0',
      expect.objectContaining({ credentials: 'include' }),
    );
    const row = getByRole('rowheader', { name: 'NEOVIM' }).closest('tr');
    const cells = row?.querySelectorAll('td');
    expect(cells?.[1]).toHaveTextContent('39,760');
    expect(cells?.[2]).toHaveTextContent('4,268');
    expect(cells?.[3]).toHaveTextContent('18,420');
    expect(cells?.[4]).toHaveTextContent('30');
    expect(cells?.[5]).toHaveTextContent('50%');
    expect(cells?.[6]).toHaveTextContent('35.57');
    expect(pilotXp({ kills: 2, shapes: 3 })).toBe(13);
    expect(getAllByRole('rowheader')[0]).toHaveTextContent('NEOVIM');
  });

  test('offers FFA with every tracked metric; other modes are coming soon', async () => {
    stubLeaderboard();
    const { getByRole, getByLabelText } = await renderLoaded();
    const sort = within(getByLabelText('Sort standings'));

    expect(getByRole('button', { name: 'FREE-FOR-ALL' })).toBeEnabled();
    for (const name of [/SQUAD 4V4/, /^CTF/, /OVERLOAD/])
      expect(getByRole('button', { name })).toBeDisabled();
    for (const name of [
      'XP',
      'KILLS',
      'SHAPES DESTROYED',
      'WINS',
      'WIN RATE',
      'K/D RATIO',
    ])
      expect(
        sort.getByRole('button', { name: new RegExp(`${name}$`) }),
      ).toBeEnabled();
  });

  test('sorts standings by kills when the kills metric is picked', async () => {
    stubLeaderboard();
    const { getByLabelText, getAllByRole } = await renderLoaded();
    expect(getAllByRole('rowheader')[1]).toHaveTextContent('KAIROS');

    fireEvent.click(
      within(getByLabelText('Sort standings')).getByRole('button', {
        name: 'KILLS',
      }),
    );
    await waitFor(() =>
      expect(getAllByRole('rowheader')[1]).toHaveTextContent('V3X_PILOT'),
    );
  });

  test('sorts standings by win rate', async () => {
    stubLeaderboard();
    const { getByLabelText, getAllByRole } = await renderLoaded();

    fireEvent.click(
      within(getByLabelText('Sort standings')).getByRole('button', {
        name: 'WIN RATE',
      }),
    );
    // V3X_PILOT 50 % et NEOVIM 50 % : l'ordre officiel départage.
    await waitFor(() => {
      expect(getAllByRole('rowheader')[0]).toHaveTextContent('NEOVIM');
      expect(getAllByRole('rowheader')[1]).toHaveTextContent('V3X_PILOT');
      expect(getAllByRole('rowheader')[2]).toHaveTextContent('ION_RIDER');
    });
  });

  test('offers page sizes up to 20 and disables navigation on a single page', async () => {
    stubLeaderboard();
    const { getByRole, getByText } = await renderLoaded();
    const select = getByRole('combobox', { name: 'Pilots per page' });
    expect(select).toHaveTextContent('20');
    expect(getByRole('button', { name: 'PREVIOUS' })).toBeDisabled();
    expect(getByRole('button', { name: 'NEXT' })).toBeDisabled();
    fireEvent.click(select);
    await waitFor(() =>
      expect(screen.getByRole('option', { name: '5' })).toBeInTheDocument(),
    );
    fireEvent.click(screen.getByRole('option', { name: '5' }));
    await waitFor(() => expect(select).toHaveTextContent('5'));
    expect(getByText(/1–5 \/ 8 PILOTS/)).toBeInTheDocument();
    fireEvent.click(getByRole('button', { name: 'NEXT' }));
    await waitFor(() => {
      expect(getByText(/6–8 \/ 8 PILOTS/)).toBeInTheDocument();
      expect(getByRole('rowheader', { name: 'VSCODE' })).toBeInTheDocument();
    });
  });

  test('renders the podium and filters standings by pilot name', async () => {
    stubLeaderboard();
    const { getByRole, getAllByText, queryByRole } = await renderLoaded();

    expect(
      getByRole('heading', { name: 'THE APEX THREE' }),
    ).toBeInTheDocument();
    expect(getAllByText('NEOVIM')).toHaveLength(2);

    fireEvent.input(getByRole('searchbox', { name: 'Search pilot' }), {
      target: { value: 'nullbyte' },
    });
    await waitFor(() => {
      expect(
        queryByRole('rowheader', { name: 'NEOVIM' }),
      ).not.toBeInTheDocument();
      expect(getByRole('rowheader', { name: 'NULLBYTE' })).toBeInTheDocument();
    });
  });

  test("shows the connected pilot's telemetry from the rankings", async () => {
    stubLeaderboard();
    const view = await renderLoaded();
    const card = within(
      view.getByRole('heading', { name: 'YOUR PILOT TELEMETRY' })
        .parentElement as HTMLElement,
    );

    expect(card.getByText('35,135')).toBeInTheDocument();
    expect(card.getByText('#3')).toBeInTheDocument();
    expect(card.getByText('40')).toBeInTheDocument();
  });

  test('asks a logged-out visitor to log in, without calling the API', async () => {
    const fetchMock = stubLeaderboard();
    setCurrentUser(null);
    const view = render(() => <Leaderboard />);

    expect(
      (await view.findAllByText('Log in to see the leaderboard.')).length,
    ).toBeGreaterThan(0);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
