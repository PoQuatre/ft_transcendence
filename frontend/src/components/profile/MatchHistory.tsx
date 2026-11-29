import type { JSX } from '@solidjs/web';
import {
  type Component,
  createEffect,
  createSignal,
  createUniqueId,
  For,
  Show,
} from 'solid-js';

import { Badge, buttonVariants } from '~/components/ui';
import { useSessionUser } from '~/lib/auth';
import {
  getMatchHistory,
  listAllFriends,
  type Match,
  playerLabel,
  type Viewer,
} from '~/lib/matches';
import { formatNumber } from '~/lib/profile';
import { cn } from '~/lib/utils';

import {
  FOCUS_PRIMARY,
  Notice,
  Pager,
  PANEL,
  PanelHeading,
  verifyEmail,
} from './shared';

type HistoryResult = Awaited<ReturnType<typeof getMatchHistory>>;
type Failure = Extract<HistoryResult, { ok: false }>;

const ERROR_MESSAGES: Record<string, string> = {
  'Module offline': 'Match history is not available on the server yet.',
  'Uplink lost': 'Could not reach the server, please try again later.',
  'Access denied': 'Log in to see the match history.',
  'Private history': "Only your friends' match history is visible.",
};

// L'historique d'un autre pilote n'est visible que s'il est ton ami.
const PRIVATE: Failure = {
  ok: false,
  title: 'Private history',
  message: '',
};
const LOGGED_OUT: Failure = { ok: false, title: 'Access denied', message: '' };

const errorMessage = (title: string): JSX.Element =>
  title === 'Email not verified'
    ? verifyEmail('see the matches')
    : (ERROR_MESSAGES[title] ?? 'Could not load the match history.');

const playedAt = (iso: string) =>
  new Date(iso).toLocaleString('fr-FR', {
    dateStyle: 'short',
    timeStyle: 'short',
  });

const MatchRow: Component<{ match: Match }> = (props) => {
  const [open, setOpen] = createSignal(false);
  const rankingId = `match-ranking-${createUniqueId()}`;
  const self = () => props.match.players.find((p) => p.self);
  // Même rang que l'écran de fin : 1 + les joueurs strictement meilleurs,
  // les ex æquo partagent donc leur place.
  const rank = () => {
    const me = self();
    if (!me) return 0;
    return (
      1 +
      props.match.players.filter(
        (p) => p.xp > me.xp || (p.xp === me.xp && p.kills > me.kills),
      ).length
    );
  };
  const tie = () => props.match.players.filter((p) => p.winner).length > 1;

  return (
    <li class="rounded-md border border-border-subtle/60 bg-surface-2/40">
      <div class="flex flex-wrap items-center gap-x-space-md gap-y-space-xs px-space-md py-space-sm font-label-data text-label-data">
        <time
          datetime={props.match.endedAt}
          class="tabular-nums text-text-secondary"
        >
          {playedAt(props.match.endedAt)}
        </time>
        <Show when={rank() > 0}>
          <span class="font-bold tabular-nums text-text-primary">
            #{rank()}
            <span class="text-text-muted">/{props.match.players.length}</span>
          </span>
        </Show>
        <Show when={self()?.winner}>
          <Badge variant="success">{tie() ? 'TIE' : 'WIN'}</Badge>
        </Show>
        <Show when={self()}>
          {(me) => (
            <span class="tabular-nums text-text-secondary">
              {formatNumber(me().kills)} kills · {formatNumber(me().shapes)}{' '}
              shapes ·{' '}
              <span class="font-bold text-accent-primary">
                +{formatNumber(me().xp)} XP
              </span>
            </span>
          )}
        </Show>
        <button
          type="button"
          aria-expanded={open() ? 'true' : 'false'}
          aria-controls={rankingId}
          onClick={() => setOpen(!open())}
          class={cn(
            buttonVariants({ variant: 'outline', size: 'sm' }),
            'ml-auto tracking-wider',
            FOCUS_PRIMARY,
          )}
        >
          RANKING <span aria-hidden="true">{open() ? '▴' : '▾'}</span>
        </button>
      </div>

      <Show when={open()}>
        <div
          id={rankingId}
          class="overflow-x-auto border-t border-border-subtle/60 px-space-md py-space-sm"
        >
          <table class="w-full text-left font-label-data text-label-data">
            <caption class="sr-only">
              Ranking of the match played on {playedAt(props.match.endedAt)}
            </caption>
            <thead class="text-text-muted">
              <tr>
                <th scope="col" class="w-8 py-1 font-normal">
                  #
                </th>
                <th scope="col" class="py-1 font-normal">
                  PILOT
                </th>
                <th scope="col" class="py-1 pl-space-sm text-right font-normal">
                  KILLS
                </th>
                <th scope="col" class="py-1 pl-space-sm text-right font-normal">
                  SHAPES
                </th>
                <th scope="col" class="py-1 pl-space-sm text-right font-normal">
                  XP
                </th>
              </tr>
            </thead>
            <tbody>
              <For each={props.match.players}>
                {(player, index) => (
                  <tr
                    class={[
                      'border-t border-border-subtle/40',
                      player.self
                        ? 'bg-accent-primary-subtle text-accent-primary'
                        : 'text-text-primary',
                    ]}
                    aria-current={player.self ? 'true' : undefined}
                  >
                    <td class="py-1.5 pl-1 tabular-nums text-text-muted">
                      {index() + 1}
                    </td>
                    <td class="py-1.5">
                      <span
                        class={player.username ? undefined : 'text-text-muted'}
                      >
                        {playerLabel(player)}
                      </span>
                      <Show when={player.winner}>
                        <span class="ml-2 text-warning-foreground">
                          ★<span class="sr-only sm:not-sr-only"> WINNER</span>
                        </span>
                      </Show>
                    </td>
                    <td class="py-1.5 pl-space-sm text-right tabular-nums">
                      {formatNumber(player.kills)}
                    </td>
                    <td class="py-1.5 pl-space-sm text-right tabular-nums">
                      {formatNumber(player.shapes)}
                    </td>
                    <td class="py-1.5 pr-1 pl-space-sm text-right font-bold tabular-nums">
                      +{formatNumber(player.xp)}
                    </td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </div>
      </Show>
    </li>
  );
};

// Historique des parties d'un pilote, avec le classement de chaque partie.
// L'API prend l'id du pilote : le tien vient de la session, celui d'un ami de
// ta liste d'amis. Dans les classements, seuls toi et tes amis gardent leur
// pseudo : les autres pilotes apparaissent en [ANONYM], les invités en [GUEST].
export const MatchHistory: Component<{ username: string; class?: string }> = (
  props,
) => {
  const session = useSessionUser();
  const [result, setResult] = createSignal<HistoryResult>();
  const [page, setPage] = createSignal(1);
  let target: { id: string; viewer: Viewer } | undefined;

  const load = async (pageNumber: number) => {
    if (!target) return;
    setResult(undefined);
    setResult(await getMatchHistory(target.id, target.viewer, pageNumber));
    setPage(pageNumber);
  };

  const open = async (
    username: string,
    me: { id: string; username: string },
  ) => {
    target = undefined;
    setResult(undefined);
    // Sans email vérifié, la liste d'amis est refusée : on voit quand même
    // son propre historique.
    const friends = await listAllFriends();
    const list = friends.ok ? friends.friends : [];
    const viewer: Viewer = {
      selfId: me.id,
      friendIds: new Set(list.map((friend) => friend.friend_id)),
    };
    const name = username.toLowerCase();
    const id =
      name === me.username.toLowerCase()
        ? me.id
        : list.find((friend) => friend.username.toLowerCase() === name)
            ?.friend_id;
    if (!id) {
      setResult(friends.ok ? PRIVATE : friends);
      return;
    }
    target = { id, viewer };
    await load(1);
  };

  // Clé texte : relire la session (après un 401 ou un 403) remplace l'objet
  // sans changer le pilote, et ne doit pas relancer le chargement.
  createEffect(
    () => {
      const me = session();
      // undefined : session pas encore connue, on attend.
      if (me === undefined) return undefined;
      return JSON.stringify([props.username, me?.id, me?.username]);
    },
    (key) => {
      if (!key) return;
      const [username, id, name] = JSON.parse(key) as [
        string,
        string | undefined,
        string | undefined,
      ];
      if (!id || !name) {
        setResult(LOGGED_OUT);
        return;
      }
      void open(username, { id, username: name });
    },
  );

  const history = () => {
    const r = result();
    return r?.ok ? r.page : undefined;
  };
  const failure = () => {
    const r = result();
    return r && !r.ok ? r : undefined;
  };

  return (
    <section
      aria-labelledby="match-history-title"
      class={cn(PANEL, props.class)}
    >
      <PanelHeading
        id="match-history-title"
        eyebrow="COMBAT LOG"
        title="Match history"
      />
      <div class="mt-space-md">
        <Show
          when={result()}
          fallback={
            <output class="block font-label-mono-caps text-label-mono-caps text-text-muted">
              SCANNING COMBAT LOG…
            </output>
          }
        >
          <Show
            when={history()}
            fallback={
              <Show when={failure()}>
                {(err) => (
                  <Notice
                    variant={
                      err().title === 'Module offline' ||
                      err().title === 'Email not verified' ||
                      err().title === 'Private history' ||
                      err().title === 'Access denied'
                        ? 'warning'
                        : 'destructive'
                    }
                    title={err().title}
                    message={errorMessage(err().title)}
                  />
                )}
              </Show>
            }
          >
            {(list) => (
              <>
                <Show
                  when={list().items.length > 0}
                  fallback={
                    <p class="font-body-sm text-body-sm text-text-secondary">
                      No matches yet.
                    </p>
                  }
                >
                  <ol class="grid gap-space-sm">
                    <For each={list().items}>
                      {(match) => <MatchRow match={match} />}
                    </For>
                  </ol>
                </Show>
                <Pager
                  label="Match history pagination"
                  page={page()}
                  totalPages={list().totalPages}
                  onPage={(pageNumber) => void load(pageNumber)}
                />
              </>
            )}
          </Show>
        </Show>
      </div>
    </section>
  );
};
