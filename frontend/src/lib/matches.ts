import { type AuthResult, getAuthenticated } from './auth';
import type { Page } from './friends';
import { pilotXp } from './level';

// username vaut null quand le serveur cache le joueur : un invité (guest)
// ou un pilote qui n'est pas ami avec celui qui regarde la page.
export type MatchPlayer = {
  username: string | null;
  guest: boolean;
  self: boolean;
  winner: boolean;
  kills: number;
  shapes: number;
  xp: number;
};

export type Match = {
  id: string;
  endedAt: string;
  players: MatchPlayer[];
};

type Failure = Extract<AuthResult, { ok: false }>;

const count = (value: unknown) =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : 0;

function toPlayer(raw: unknown): MatchPlayer | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const p = raw as Record<string, unknown>;
  const kills = count(p.kills);
  const shapes = count(p.shapes);
  return {
    username:
      typeof p.username === 'string' && p.username !== '' ? p.username : null,
    guest: p.guest === true,
    self: p.self === true,
    winner: p.winner === true,
    kills,
    shapes,
    xp: typeof p.xp === 'number' ? count(p.xp) : pilotXp({ kills, shapes }),
  };
}

function toMatch(raw: unknown): Match | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const m = raw as Record<string, unknown>;
  if (typeof m.id !== 'string' || typeof m.ended_at !== 'string') {
    return undefined;
  }
  if (Number.isNaN(Date.parse(m.ended_at)) || !Array.isArray(m.players)) {
    return undefined;
  }
  const players = m.players
    .map(toPlayer)
    .filter((p): p is MatchPlayer => p !== undefined)
    // Même classement que l'écran de fin : meilleure XP, puis le plus de kills.
    .toSorted((a, b) => b.xp - a.xp || b.kills - a.kills);
  return { id: m.id, endedAt: m.ended_at, players };
}

// GET /api/users/:username/matches?page=N -> 200
// { matches: [{ id, ended_at, players: [{ username, guest, self, winner,
//   kills, shapes, xp }] }], total_pages, current_page }
export async function getMatchHistory(
  username: string,
  page = 1,
): Promise<{ ok: true; page: Page<Match> } | Failure> {
  const result = await getAuthenticated(
    `/api/users/${encodeURIComponent(username)}/matches?page=${page}`,
  );
  if (!result.ok) return result;
  const body = (result.data ?? {}) as Record<string, unknown>;
  const matches = Array.isArray(body.matches)
    ? body.matches.map(toMatch).filter((m): m is Match => m !== undefined)
    : [];
  return {
    ok: true,
    page: {
      items: matches,
      totalPages: Math.max(1, count(body.total_pages)),
      currentPage: Math.max(1, count(body.current_page) || page),
    },
  };
}

export const playerLabel = (player: MatchPlayer) =>
  player.username ?? (player.guest ? '[GUEST]' : '[ANONYM]');
