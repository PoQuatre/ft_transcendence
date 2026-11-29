import { type Component, createSignal, onSettled, Show } from 'solid-js';

import type { LobbyPlayer } from './ScoreBar';

export type Death = {
  killerId?: string;
  respawnMs: number;
  receivedAt: number;
};

export type DeathScreenProps = {
  death: Death;
  players: LobbyPlayer[];
  selfId?: string;
  onRespawn: () => void;
};

export const DeathScreen: Component<DeathScreenProps> = (props) => {
  const [now, setNow] = createSignal(performance.now());

  onSettled(() => {
    const timer = setInterval(() => {
      const t = performance.now();
      setNow(t);
      if (t - props.death.receivedAt >= props.death.respawnMs) {
        props.onRespawn();
      }
    }, 100);
    return () => clearInterval(timer);
  });

  const left = () =>
    Math.max(0, props.death.respawnMs - (now() - props.death.receivedAt));
  const seconds = () => Math.ceil(left() / 1000);
  const progress = () =>
    props.death.respawnMs > 0 ? 1 - left() / props.death.respawnMs : 1;
  const killer = () =>
    props.death.killerId === props.selfId
      ? undefined
      : props.players.find((p) => p.id === props.death.killerId);
  const self = () => props.players.find((p) => p.id === props.selfId);

  return (
    <div class="absolute inset-0 z-10 flex items-center justify-center bg-error-background/40 p-margin-mobile backdrop-blur-[2px]">
      <section
        aria-labelledby="death-title"
        class="w-full max-w-sm rounded-lg border border-error-border/70 bg-surface-1/90 p-space-lg text-center font-mono shadow-glow-pink-sm"
      >
        <p class="text-[11px] tracking-widest text-text-muted uppercase">
          Tank destroyed
        </p>
        <h2
          id="death-title"
          class="mt-space-sm text-3xl font-bold tracking-wide text-error-foreground uppercase"
        >
          You died
        </h2>
        <Show when={killer()}>
          {(by) => (
            <p class="mt-space-xs text-xs text-text-secondary">
              Destroyed by{' '}
              <span class="text-text-primary">{by().username}</span>
            </p>
          )}
        </Show>

        <p class="mt-space-lg text-6xl font-bold text-text-primary tabular-nums">
          {seconds()}
        </p>
        <progress
          class="mt-space-sm block h-1 w-full appearance-none overflow-hidden rounded-pill bg-surface-2 [&::-moz-progress-bar]:bg-accent-primary [&::-webkit-progress-bar]:bg-surface-2 [&::-webkit-progress-value]:bg-accent-primary"
          aria-label="Respawn"
          max={100}
          value={Math.round(progress() * 100)}
        />
        <p class="mt-space-sm text-[11px] tracking-widest text-text-muted uppercase">
          Respawning…
        </p>

        <Show when={self()}>
          {(me) => (
            <p class="mt-space-md text-[11px] tracking-widest text-text-muted uppercase">
              Your round:{' '}
              <span class="text-text-primary">{me().xp ?? 0} XP</span> ·{' '}
              {me().kills ?? 0} kills · {me().shapes ?? 0} shapes
            </p>
          )}
        </Show>
      </section>
    </div>
  );
};
