import { type Component, createSignal, For, onSettled, Show } from 'solid-js';

import type { LobbyPlayer } from './ScoreBar';

export type MatchResult = {
  players: LobbyPlayer[];
  nextRoundMs: number;
  receivedAt: number;
};

export type MatchEndScreenProps = {
  result: MatchResult;
  selfId?: string;
};

// Classement final : meilleure XP en premier, à égalité le plus de kills.
const ranked = (players: LobbyPlayer[]) =>
  players.toSorted(
    (a, b) => (b.xp ?? 0) - (a.xp ?? 0) || (b.kills ?? 0) - (a.kills ?? 0),
  );

const value = (n?: number) => (n ?? 0).toLocaleString('en-US');

export const MatchEndScreen: Component<MatchEndScreenProps> = (props) => {
  const [now, setNow] = createSignal(performance.now());

  onSettled(() => {
    const timer = setInterval(() => {
      const t = performance.now();
      setNow(t);
    }, 250);
    return () => clearInterval(timer);
  });

  const players = () => ranked(props.result.players);
  const winners = () => {
    const [first] = players();
    if (!first?.xp) return [];
    return players().filter(
      (p) => p.xp === first.xp && (p.kills ?? 0) === (first.kills ?? 0),
    );
  };
  const won = () => winners().some((p) => p.id === props.selfId);
  const playerRank = (player: LobbyPlayer) =>
    1 +
    players().filter(
      (p) =>
        (p.xp ?? 0) > (player.xp ?? 0) ||
        ((p.xp ?? 0) === (player.xp ?? 0) &&
          (p.kills ?? 0) > (player.kills ?? 0)),
    ).length;
  const rank = () => {
    const self = players().find((p) => p.id === props.selfId);
    return self ? playerRank(self) : 0;
  };
  const left = () =>
    Math.max(0, props.result.nextRoundMs - (now() - props.result.receivedAt));
  const nextRound = () => Math.ceil(left() / 1000);
  const title = () => {
    if (winners().length > 1) return 'Tie';
    if (won()) return 'You win';
    const name = winners()[0]?.username;
    return name ? `${name} wins` : 'No winner';
  };

  return (
    <div class="absolute inset-0 z-10 flex items-center justify-center bg-background/70 p-margin-mobile backdrop-blur-sm">
      <section
        aria-labelledby="match-end-title"
        class="w-full max-w-xl rounded-lg border border-accent-primary/60 bg-surface-1/95 p-space-lg font-mono shadow-glow-cyan-ambient"
      >
        <header class="text-center">
          <p class="text-[11px] tracking-widest text-text-muted uppercase">
            Round over
          </p>
          <h2
            id="match-end-title"
            class={[
              'mt-space-sm text-3xl font-bold tracking-wide uppercase sm:text-4xl',
              won()
                ? 'text-accent-primary text-glow-cyan'
                : 'text-text-primary',
            ]}
          >
            {title()}
          </h2>
          <Show when={rank() > 0}>
            <p class="mt-space-xs text-xs text-text-secondary">
              You finished #{rank()} of {players().length}
            </p>
          </Show>
        </header>

        <table class="mt-space-lg w-full text-left text-xs">
          <caption class="sr-only">Final ranking</caption>
          <thead class="text-[10px] tracking-widest text-text-muted uppercase">
            <tr>
              <th scope="col" class="w-8 py-1 font-normal">
                #
              </th>
              <th scope="col" class="py-1 font-normal">
                Player
              </th>
              <th scope="col" class="py-1 text-right font-normal">
                Kills
              </th>
              <th scope="col" class="py-1 text-right font-normal">
                Shapes
              </th>
              <th scope="col" class="py-1 text-right font-normal">
                XP
              </th>
            </tr>
          </thead>
          <tbody>
            <For each={players()}>
              {(player) => (
                <tr
                  class={[
                    'border-t border-border-subtle/60',
                    player.id === props.selfId
                      ? 'bg-accent-primary-subtle text-accent-primary'
                      : 'text-text-primary',
                  ]}
                  aria-current={player.id === props.selfId ? 'true' : undefined}
                >
                  <td class="py-1.5 pl-1 text-text-muted">
                    {playerRank(player)}
                  </td>
                  <td class="py-1.5">
                    {player.username}
                    <Show when={winners().some((p) => p.id === player.id)}>
                      <span class="ml-2 text-[10px] text-warning-foreground">
                        ★ WINNER
                      </span>
                    </Show>
                  </td>
                  <td class="py-1.5 text-right">{value(player.kills)}</td>
                  <td class="py-1.5 text-right">{value(player.shapes)}</td>
                  <td class="py-1.5 pr-1 text-right font-bold">
                    +{value(player.xp)}
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>

        <p class="mt-space-lg text-center text-[11px] tracking-widest text-text-muted uppercase">
          Next round in <span class="text-accent-primary">{nextRound()}s</span>
        </p>
      </section>
    </div>
  );
};
