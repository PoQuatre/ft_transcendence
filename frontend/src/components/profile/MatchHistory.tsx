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
import { getMatchHistory, type Match, playerLabel } from '~/lib/matches';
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

const ERROR_MESSAGES: Record<string, string> = {
  'Module offline': 'Match history is not available on the server yet.',
  'Uplink lost': 'Could not reach the server, please try again later.',
};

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
  const rank = () => props.match.players.findIndex((p) => p.self) + 1;
  const self = () => props.match.players.find((p) => p.self);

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
          <Badge variant="success">WIN</Badge>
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
// Les invités apparaissent en [GUEST], les pilotes qui ne sont pas amis avec
// celui qui regarde en [ANONYM] : c'est le serveur qui cache leur pseudo.
export const MatchHistory: Component<{ username: string; class?: string }> = (
  props,
) => {
  const [result, setResult] = createSignal<HistoryResult>();
  const [page, setPage] = createSignal(1);

  const load = async (username: string, target: number) => {
    setResult(undefined);
    setResult(await getMatchHistory(username, target));
    setPage(target);
  };

  createEffect(
    () => props.username,
    (username) => {
      void load(username, 1);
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
                      err().title === 'Email not verified'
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
                  onPage={(target) => void load(props.username, target)}
                />
              </>
            )}
          </Show>
        </Show>
      </div>
    </section>
  );
};
