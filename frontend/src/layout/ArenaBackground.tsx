import type { Component } from 'solid-js';

// Grille tactique et halos d'ambiance, fixés derrière le contenu de la page.
export const ArenaBackground: Component = () => (
  <div aria-hidden="true" class="fixed inset-0 z-0 pointer-events-none">
    <div class="absolute inset-0 tactical-grid opacity-80" />
    <div class="absolute -top-48 -left-32 w-96 h-96 bg-accent-primary/15 rounded-pill blur-3xl" />
    <div class="absolute top-1/3 -right-48 w-96 h-96 bg-accent-secondary/15 rounded-pill blur-3xl" />
    <div class="absolute -bottom-48 left-1/3 w-96 h-96 bg-accent-secondary/10 rounded-pill blur-3xl" />
  </div>
);
