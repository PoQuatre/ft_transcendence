import { type Component, createSignal, onSettled } from 'solid-js';

export const MAX_PLAYERS = 8;

export type LobbyPlayer = {
  id: string;
  username: string;
  xp?: number;
  kills?: number;
  shapes?: number;
};

// Le serveur envoie remainingMs avec chaque LobbyState, la barre décompte
// ensuite toute seule à partir de receivedAt.
export type ScoreBarProps = {
  players: LobbyPlayer[];
  selfId?: string;
  remainingMs?: number;
  receivedAt: number;
};

const EMPTY = '—';

const number = (value?: number) =>
  value === undefined ? EMPTY : value.toLocaleString('en-US');

const clock = (ms: number) => {
  const seconds = Math.ceil(ms / 1000);
  const minutes = String(Math.floor(seconds / 60)).padStart(2, '0');
  return `${minutes}:${String(seconds % 60).padStart(2, '0')}`;
};

const Stat: Component<{ label: string; value: string; class?: string }> = (
  props,
) => (
  <div class={['flex items-baseline gap-2 whitespace-nowrap', props.class]}>
    <dt class="text-text-muted">{props.label}</dt>
    <dd class="text-text-primary">{props.value}</dd>
  </div>
);

export const ScoreBar: Component<ScoreBarProps> = (props) => {
  const [now, setNow] = createSignal(performance.now());

  onSettled(() => {
    const timer = setInterval(() => setNow(performance.now()), 500);
    return () => clearInterval(timer);
  });

  const self = () => props.players.find((player) => player.id === props.selfId);
  const remaining = () =>
    props.remainingMs === undefined
      ? undefined
      : Math.max(0, props.remainingMs - Math.max(0, now() - props.receivedAt));

  return (
    <div class="flex min-h-8 shrink-0 flex-wrap items-center gap-y-1 border-b border-border-subtle/85 bg-surface-1/90 px-margin-mobile py-1 font-mono text-[11px] font-bold tracking-widest uppercase sm:px-margin sm:py-0">
      <dl class="flex items-center gap-space-md sm:gap-space-lg">
        <Stat label="XP" value={number(self()?.xp)} />
        <Stat label="KILLS" value={number(self()?.kills)} />
        <Stat label="SHAPES" value={number(self()?.shapes)} />
      </dl>
      <dl class="ml-auto flex items-center gap-space-md sm:gap-space-lg">
        <Stat
          label="PLAYERS"
          value={`${props.players.length}/${MAX_PLAYERS}`}
        />
        <div class="flex items-baseline gap-2 whitespace-nowrap">
          <dt class="text-text-muted">TIME</dt>
          <dd
            class={
              (remaining() ?? Infinity) <= 30_000
                ? 'text-error-foreground'
                : 'text-accent-primary'
            }
          >
            {remaining() === undefined ? EMPTY : clock(remaining()!)}
          </dd>
        </div>
      </dl>
    </div>
  );
};
