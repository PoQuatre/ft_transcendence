import { Title } from '@solidjs/meta';
import { useNavigate, useSearchParams } from '@solidjs/router';
import { createSignal, onSettled, Show } from 'solid-js';

import { AuthCard } from '~/components/auth/AuthCard';
import { ArenaBackground } from '~/layout/ArenaBackground';
import { type AuthResult, verifyEmailTwoFactor } from '~/lib/auth';

const MISSING_TOKEN: Extract<AuthResult, { ok: false }> = {
  ok: false,
  title: 'Invalid link',
  message:
    'Ce lien de connexion est incomplet. Reconnecte-toi pour en recevoir un nouveau.',
};

// Page ouverte par le lien du mail de la 2FA : /2fa/verify?token=…
// Elle valide le lien tout de suite, puis envoie le pilote dans l'arène.
export default function VerifyTwoFactor() {
  const navigate = useNavigate();
  const [search] = useSearchParams<{ token: string }>();
  const [error, setError] = createSignal<Extract<AuthResult, { ok: false }>>();

  onSettled(() => {
    const token = typeof search.token === 'string' ? search.token : '';
    if (!token) {
      setError(MISSING_TOKEN);
      return;
    }
    void verifyEmailTwoFactor(token).then((result) => {
      if (result.ok) navigate('/', { replace: true });
      else setError(result);
    });
  });

  return (
    <>
      <Title>Two-factor login - FT_TRANSCENDENCE</Title>
      <ArenaBackground />
      <AuthCard mode="twofa" error={error()}>
        <Show
          when={error()}
          fallback={
            <output class="mt-space-lg flex items-center justify-center gap-space-sm font-label-mono-caps text-label-mono-caps text-accent-primary">
              <span class="h-2 w-2 animate-pulse bg-accent-primary shadow-glow-cyan" />
              VERIFYING UPLINK…
            </output>
          }
        >
          <a
            href="/login"
            class="mt-space-lg block rounded-md border border-accent-primary bg-accent-primary px-6 py-3 text-center font-mono text-xs font-extrabold tracking-widest text-accent-primary-on uppercase no-underline shadow-glow-cyan transition-colors hover:bg-accent-primary-hover"
          >
            Log in again
          </a>
        </Show>
      </AuthCard>
    </>
  );
}
