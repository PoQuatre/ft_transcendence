import { type AuthResult, getAuthenticated } from './auth';
import { type Friend, listFriends, type Page } from './friends';
import { pilotXp } from './level';

// Un joueur d'une partie, tel qu'affiché : username vaut null quand on cache
// le joueur (un invité, un compte supprimé, ou un pilote qui n'est pas ami
// avec celui qui regarde).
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

// Ce que celui qui regarde a le droit de voir : son id et ceux de ses amis.
export type Viewer = { selfId: string | undefined; friendIds: Set<string> };

type Failure = Extract<AuthResult, { ok: false }>;

export const MATCHES_PER_PAGE = 10;

const count = (value: unknown) =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : 0;

// GET /api/users/{id}/matches : user_id et username valent null pour un invité
// ou un compte supprimé ; user_status vaut registered, guest ou deleted.
function toPlayer(raw: unknown, viewer: Viewer): MatchPlayer | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const p = raw as Record<string, unknown>;
  const userId = typeof p.user_id === 'string' ? p.user_id : undefined;
  const self = userId !== undefined && userId === viewer.selfId;
  const visible =
    userId !== undefined && (self || viewer.friendIds.has(userId));
  const kills = count(p.kills);
  const shapes = count(p.destroyed_resources);
  return {
    username:
      visible && typeof p.username === 'string' && p.username !== ''
        ? p.username
        : null,
    guest: p.user_status === 'guest',
    self,
    winner: false,
    kills,
    shapes,
    xp:
      typeof p.total_xp === 'number'
        ? count(p.total_xp)
        : pilotXp({ kills, shapes }),
  };
}

function toMatch(raw: unknown, viewer: Viewer): Match | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const m = raw as Record<string, unknown>;
  if (
    typeof m.match_id !== 'string' ||
    typeof m.ended_at !== 'string' ||
    Number.isNaN(Date.parse(m.ended_at)) ||
    !Array.isArray(m.players)
  ) {
    return undefined;
  }
  const players = m.players
    .map((player) => toPlayer(player, viewer))
    .filter((p): p is MatchPlayer => p !== undefined)
    // Même classement que l'écran de fin : meilleure XP, puis le plus de kills.
    .toSorted((a, b) => b.xp - a.xp || b.kills - a.kills);
  // Mêmes gagnants que l'écran de fin : tous les joueurs à égalité avec le
  // premier (XP puis kills), s'il a marqué quelque chose.
  const first = players[0];
  if (first && first.xp > 0) {
    for (const player of players) {
      if (player.xp === first.xp && player.kills === first.kills) {
        player.winner = true;
      }
    }
  }
  return { id: m.match_id, endedAt: m.ended_at, players };
}

// GET /api/users/{id}/matches?limit=&offset= -> 200
// { matches: [{ match_id, ended_at, players: [...] }], limit, offset }.
// L'API ne donne pas le total : on demande une partie de plus pour savoir
// s'il existe une page suivante.
export async function getMatchHistory(
  userId: string,
  viewer: Viewer,
  page = 1,
): Promise<{ ok: true; page: Page<Match> } | Failure> {
  const offset = (page - 1) * MATCHES_PER_PAGE;
  const result = await getAuthenticated(
    `/api/users/${encodeURIComponent(userId)}/matches?limit=${MATCHES_PER_PAGE + 1}&offset=${offset}`,
  );
  if (!result.ok) return result;
  const body = (result.data ?? {}) as Record<string, unknown>;
  const raw = Array.isArray(body.matches) ? body.matches : [];
  const items = raw
    .slice(0, MATCHES_PER_PAGE)
    .map((match) => toMatch(match, viewer))
    .filter((m): m is Match => m !== undefined);
  const hasNext = raw.length > MATCHES_PER_PAGE;
  return {
    ok: true,
    page: {
      items,
      totalPages: hasNext ? page + 1 : page,
      currentPage: page,
    },
  };
}

// Toute la liste d'amis (le backend en renvoie 25 par page) : la première
// page donne le nombre de pages, les suivantes sont demandées ensemble.
export async function listAllFriends(): Promise<
  { ok: true; friends: Friend[] } | Failure
> {
  const first = await listFriends(1);
  if (!first.ok) return first;
  const rest = await Promise.all(
    Array.from({ length: Math.max(0, first.page.totalPages - 1) }, (_, i) =>
      listFriends(i + 2),
    ),
  );
  const friends = [...first.page.items];
  for (const page of rest) {
    if (!page.ok) return page;
    friends.push(...page.page.items);
  }
  return { ok: true, friends };
}

export const playerLabel = (player: MatchPlayer) =>
  player.username ?? (player.guest ? '[GUEST]' : '[ANONYM]');
