import { Title } from '@solidjs/meta';
import type { RouteDefinition } from '@solidjs/router';
import { httpStatus } from '@solidjs/web';

import { ArenaBackground } from '~/layout/ArenaBackground';
import { paths } from '~/router';

// The catch-all route. httpStatus() is a no-op in the browser and takes
// effect when SSR is enabled; it runs in preload so the status code is set
// before the response head flushes.
export const route = {
  preload: () => httpStatus(404),
} satisfies RouteDefinition;

export default function NotFound() {
  return (
    <>
      <Title>Not Found - FT_TRANSCENDENCE</Title>
      <ArenaBackground />
      <section class="relative z-10 container mx-auto flex flex-1 flex-col items-center justify-center gap-space-md px-margin py-12 text-center font-mono">
        <p class="text-xs font-bold tracking-widest text-accent-primary uppercase">
          // Error 404
        </p>
        <h1 class="text-4xl font-extrabold tracking-tight text-white uppercase md:text-5xl">
          Signal <span class="text-accent-primary neon-text-cyan">lost</span>
        </h1>
        <p class="max-w-md text-sm text-text-muted">
          This page does not exist or has moved.
        </p>
        <a
          href={paths()}
          class="rounded-md border border-accent-primary bg-accent-primary px-6 py-3 text-xs font-extrabold tracking-widest text-accent-primary-on uppercase no-underline shadow-glow-cyan transition-colors hover:bg-accent-primary-hover focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-focus-primary"
        >
          Back to the arena
        </a>
      </section>
    </>
  );
}
