import { type AuthResult, getAuthenticated } from './auth';

type Failure = Extract<AuthResult, { ok: false }>;

// Stats de jeu d'un pilote, cumulées sur tous ses matchs terminés.
// rank : place au classement (XP total, puis kills ; les ex æquo partagent
// la place). Un pilote qui n'a jamais joué a des stats à zéro et la dernière
// place : il est affiché « non classé ».
export type PilotRecord = {
  userId: string;
  username: string;
  rank: number;
  matches: number;
  wins: number;
  kills: number;
  shapes: number;
  deaths: number;
  xp: number;
  bestXp: number;
};

const UNEXPECTED: Failure = {
  ok: false,
  title: 'Uplink lost',
  message: 'Réponse inattendue du serveur, réessaie.',
};

const count = (value: unknown) =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0
    ? Math.floor(value)
    : 0;

function toRecord(raw: unknown): PilotRecord | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const r = raw as Record<string, unknown>;
  if (typeof r.user_id !== 'string' || typeof r.username !== 'string') {
    return undefined;
  }
  return {
    userId: r.user_id,
    username: r.username,
    rank: count(r.rank),
    matches: count(r.matches),
    wins: count(r.wins),
    kills: count(r.kills),
    shapes: count(r.destroyed_resources),
    deaths: count(r.deaths),
    xp: count(r.total_xp),
    bestXp: count(r.best_xp),
  };
}

export const isRanked = (stats: PilotRecord) => stats.matches > 0;

// Pourcentage de matchs gagnés, undefined sans match joué.
export const winRate = (stats: PilotRecord) =>
  stats.matches > 0 ? (stats.wins / stats.matches) * 100 : undefined;

// Kills par mort ; sans mort, le K/D vaut le nombre de kills.
export const killDeathRatio = (stats: PilotRecord) =>
  stats.kills / Math.max(stats.deaths, 1);

// GET /api/users/{id ou pseudo}/stats -> 200 { user_id, username, rank,
// matches, wins, kills, destroyed_resources, deaths, total_xp, best_xp },
// 404 "user not found". Réservé aux connectés (session ou clé API).
export async function getPilotStats(
  user: string,
): Promise<{ ok: true; stats: PilotRecord } | Failure> {
  const result = await getAuthenticated(
    `/api/users/${encodeURIComponent(user)}/stats`,
  );
  if (!result.ok) return result;
  const stats = toRecord(result.data);
  return stats ? { ok: true, stats } : UNEXPECTED;
}

// Le backend renvoie au plus 100 pilotes par requête.
export const LEADERBOARD_PAGE_SIZE = 100;

async function getLeaderboardPage(
  offset: number,
): Promise<{ ok: true; players: PilotRecord[]; total: number } | Failure> {
  const result = await getAuthenticated(
    `/api/leaderboard?limit=${LEADERBOARD_PAGE_SIZE}&offset=${offset}`,
  );
  if (!result.ok) return result;
  const body = (result.data ?? {}) as Record<string, unknown>;
  const raw = Array.isArray(body.players) ? body.players : [];
  return {
    ok: true,
    players: raw.map(toRecord).filter((p): p is PilotRecord => p !== undefined),
    total: count(body.total),
  };
}

// GET /api/leaderboard?limit=&offset= -> 200 { players, total, limit, offset } :
// les pilotes qui ont fini au moins un match, déjà dans l'ordre du classement.
// La page trie, cherche et pagine elle-même : on lit donc tout le classement,
// la première page donne le total et les suivantes sont demandées ensemble.
export async function getLeaderboard(): Promise<
  { ok: true; players: PilotRecord[] } | Failure
> {
  const first = await getLeaderboardPage(0);
  if (!first.ok) return first;
  const pages = Math.ceil(first.total / LEADERBOARD_PAGE_SIZE);
  const rest = await Promise.all(
    Array.from({ length: Math.max(0, pages - 1) }, (_, i) =>
      getLeaderboardPage((i + 1) * LEADERBOARD_PAGE_SIZE),
    ),
  );
  const players = [...first.players];
  for (const page of rest) {
    if (!page.ok) return page;
    players.push(...page.players);
  }
  return { ok: true, players };
}
