import { createEffect, createMemo, createSignal, For, Show } from 'solid-js';

import { Badge, SegmentedProgress } from '~/components/ui';
import { useSessionUser } from '~/lib/auth';
import { levelProgress } from '~/lib/level';
import { formatNumber } from '~/lib/profile';
import {
  getPilotStats,
  isRanked,
  killDeathRatio,
  type PilotRecord,
  winRate,
} from '~/lib/stats';

import { Notice, PANEL, PanelHeading } from './shared';

type StatsResult = Awaited<ReturnType<typeof getPilotStats>>;
type Failure = Extract<StatsResult, { ok: false }>;

const COMING_SOON = 'COMING SOON';

// Tuile de stat : surface-2 pour se détacher de la carte (surface-1), rayon md.
const TILE = 'rounded-md border border-border-subtle/60 bg-surface-2/40';

// Les messages de lib/auth.ts sont en français : la page profil affiche sa
// propre version anglaise, à partir du titre.
const ERROR_MESSAGES: Record<string, string> = {
  'Access denied': 'Log in to see the pilot stats.',
  'Module offline': 'Pilot stats are not available on the server yet.',
  'Unknown pilot': 'No pilot with this call-sign.',
  'Uplink lost': 'Could not reach the server, please try again later.',
};
const WARNINGS = new Set(['Access denied', 'Module offline', 'Unknown pilot']);

const LOGGED_OUT: Failure = { ok: false, title: 'Access denied', message: '' };

// Le contenu une fois les stats reçues : niveau, tuiles et progression.
function StatsView(props: { stats: PilotRecord }) {
  const level = createMemo(() => levelProgress(props.stats.xp));

  const cells = () => {
    const s = props.stats;
    const rate = winRate(s);
    return [
      { label: 'TOTAL XP', value: formatNumber(s.xp) },
      { label: 'MATCHES', value: formatNumber(s.matches) },
      {
        label: 'WIN RATE',
        value: rate === undefined ? '—' : `${Math.round(rate)}%`,
        hint: `${formatNumber(s.wins)} WINS`,
      },
      { label: 'KILLS', value: formatNumber(s.kills) },
      {
        label: 'K/D',
        value: isRanked(s) ? killDeathRatio(s).toFixed(2) : '—',
        hint: `${formatNumber(s.deaths)} DEATHS`,
      },
      {
        label: 'RANK',
        value: isRanked(s) ? `#${formatNumber(s.rank)}` : 'UNRANKED',
        muted: !isRanked(s),
      },
    ];
  };

  return (
    <>
      <div class="mt-space-md grid gap-space-md md:grid-cols-[auto_1fr]">
        <div class="flex flex-col items-center justify-center rounded-md border border-accent-primary/40 bg-accent-primary-subtle/40 px-space-lg py-space-md text-center shadow-glow-cyan-sm">
          <p class="font-label-data text-label-data text-text-muted">
            PILOT LEVEL
          </p>
          <p class="font-stat-counter text-display-hero-mobile font-bold tabular-nums text-accent-primary neon-text-cyan md:text-display-hero">
            {level().level}
          </p>
          <p class="mt-space-xs font-label-data text-label-data font-bold tabular-nums text-text-secondary">
            {formatNumber(level().current)} / {formatNumber(level().span)} XP
          </p>
        </div>

        <dl class="grid grid-cols-2 gap-space-sm sm:grid-cols-3">
          <For each={cells()}>
            {(cell) => (
              <div class={`${TILE} px-space-md py-space-sm`}>
                <dt class="font-label-data text-label-data text-text-muted">
                  {cell.label}
                </dt>
                <dd
                  class={[
                    'mt-space-xs font-label-data font-bold tabular-nums',
                    cell.muted
                      ? 'text-label-data text-text-muted'
                      : 'text-body-lg text-text-primary',
                  ]}
                >
                  {cell.value}
                </dd>
                <Show when={cell.hint}>
                  <dd class="font-label-data text-label-data tabular-nums text-text-muted">
                    {cell.hint}
                  </dd>
                </Show>
              </div>
            )}
          </For>
        </dl>
      </div>

      <div class="mt-space-md rounded-md border border-accent-primary/30 bg-accent-primary-subtle/40 p-space-md">
        <div class="mb-space-sm flex flex-wrap items-center justify-between gap-space-sm font-label-data text-label-data">
          <span class="font-bold text-accent-primary">LEVEL PROGRESS</span>
          <span class="tabular-nums text-text-secondary">
            {formatNumber(level().remaining)} XP TO LVL {level().next}
          </span>
        </div>
        <SegmentedProgress
          value={level().current}
          max={level().span}
          color="pink"
          striped
          label={`Progress from level ${level().level} to level ${level().next}`}
          valueText={`${formatNumber(level().current)} / ${formatNumber(level().span)} XP — ${formatNumber(level().remaining)} XP to level ${level().next}`}
        />
        <div class="mt-space-sm flex items-center justify-between font-label-data text-label-data font-bold">
          <span class="text-accent-secondary">◇ LVL {level().level}</span>
          <span class="text-accent-primary">LVL {level().next} ◇</span>
        </div>
      </div>
    </>
  );
}

// Bloc de stats inspiré de PilotTelemetry (leaderboard), lu sur
// GET /api/users/{pseudo}/stats : les stats sont publiques pour les pilotes
// connectés (politique de confidentialité), même hors amis. Seul le classé
// ELO reste en « coming soon ». Le niveau suit les règles du leaderboard
// (lib/level.ts).
export function PilotStatsPanel(props: { username: string }) {
  const session = useSessionUser();
  const [result, setResult] = createSignal<StatsResult>();
  // Dernier pilote demandé : une réponse plus ancienne est ignorée.
  let latest = '';

  const load = async (username: string) => {
    latest = username;
    setResult(undefined);
    const next = await getPilotStats(username);
    if (latest === username) setResult(next);
  };

  // Clé texte : relire la session sans changer de pilote ne relance rien.
  createEffect(
    () => {
      const me = session();
      // undefined : session pas encore connue, on attend.
      if (me === undefined) return undefined;
      return JSON.stringify([props.username, me?.id ?? null]);
    },
    (key) => {
      if (!key) return;
      const [username, id] = JSON.parse(key) as [string, string | null];
      if (!id) {
        latest = '';
        setResult(LOGGED_OUT);
        return;
      }
      void load(username);
    },
  );

  const stats = () => {
    const r = result();
    return r?.ok ? r.stats : undefined;
  };
  const failure = () => {
    const r = result();
    return r && !r.ok ? r : undefined;
  };

  return (
    <section aria-labelledby="pilot-stats-title" class={PANEL}>
      <PanelHeading
        id="pilot-stats-title"
        eyebrow="TELEMETRY"
        title="Pilot stats"
      />

      <Show
        when={result()}
        fallback={
          <output class="mt-space-md block font-label-mono-caps text-label-mono-caps text-text-muted">
            SCANNING TELEMETRY…
          </output>
        }
      >
        <Show
          when={stats()}
          fallback={
            <Show when={failure()}>
              {(err) => (
                <div class="mt-space-md">
                  <Notice
                    variant={
                      WARNINGS.has(err().title) ? 'warning' : 'destructive'
                    }
                    title={err().title}
                    message={
                      ERROR_MESSAGES[err().title] ??
                      'Could not load the pilot stats.'
                    }
                  />
                </div>
              )}
            </Show>
          }
        >
          {(s) => <StatsView stats={s()} />}
        </Show>
      </Show>

      <div class="mt-space-md flex flex-wrap items-center justify-between gap-space-sm rounded-md border border-dashed border-border-default/60 p-space-md">
        <span class="font-label-data text-label-data font-bold text-text-muted">
          RANKED // ELO &amp; DIVISIONS
        </span>
        <Badge variant="outline">{COMING_SOON}</Badge>
      </div>
    </section>
  );
}
