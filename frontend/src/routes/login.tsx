import { Title } from '@solidjs/meta';
import { useNavigate, useSearchParams } from '@solidjs/router';
import { createSignal, Show } from 'solid-js';

import { AuthCard } from '~/components/auth/AuthCard';
import { FIELD_LABEL } from '~/components/settings/form';
import { Button, Input, Kbd, PasswordInput, Switch } from '~/components/ui';
import { ArenaBackground } from '~/layout/ArenaBackground';
import { type AuthResult, login, verifyTotpTwoFactor } from '~/lib/auth';

// Affiché au retour de /reset-password (?reset=done).
const RESET_DONE = {
  title: 'Password updated',
  message: 'Connecte-toi avec ton nouveau mot de passe.',
};

// Compte protégé par la 2FA email : le backend vient d'envoyer un lien.
const TWO_FACTOR_SENT = {
  title: 'Check your inbox',
  message:
    "Un lien de connexion vient de t'être envoyé par mail. Ouvre-le dans ce navigateur : il est valable 10 minutes.",
};

// Compte protégé par une application d'authentification (TOTP) : le backend
// attend le code à 6 chiffres qu'elle affiche.
const TOTP_REQUIRED = {
  title: 'Authenticator code',
  message:
    "Ouvre ton application d'authentification et entre le code à 6 chiffres de Transcendence. Tu as 10 minutes.",
};

const CODE_RE = /^\d{6}$/;

export default function Login() {
  const navigate = useNavigate();
  const [search] = useSearchParams<{ reset: string }>();
  const [error, setError] = createSignal<Extract<AuthResult, { ok: false }>>();
  const [pending, setPending] = createSignal(false);
  const [emailValue, setEmailValue] = createSignal('');
  const [staySignedIn, setStaySignedIn] = createSignal(false);
  // Méthode de 2FA demandée par le backend ("email", "totp"), ou undefined
  // tant que le mot de passe n'est pas validé.
  const [twoFactor, setTwoFactor] = createSignal<string>();

  const backToLogin = () => {
    setTwoFactor(undefined);
    setError(undefined);
  };

  const submit = async (form: HTMLFormElement) => {
    const data = new FormData(form);
    const email = (data.get('email') as string)?.trim() ?? '';
    const password = (data.get('password') as string) ?? '';

    // Détection immédiate si le joueur a entré son Pseudo au lieu de son Email
    if (!email || !email.includes('@')) {
      setError({
        ok: false,
        title: 'EMAIL REQUIS (PAS LE PSEUDO)',
        message:
          'Veuillez saisir votre adresse email complète (ex: pilote@example.com) et non votre Call-Sign.',
      });
      return;
    }

    setPending(true);
    setError(undefined);
    const result = await login({
      email,
      password,
      staySignedIn: staySignedIn(),
    });
    setPending(false);

    if (result.ok && result.twoFactor) {
      setTwoFactor(result.twoFactor);
    } else if (result.ok) {
      navigate('/');
    } else {
      setError(result);
    }
  };

  const verifyCode = async (form: HTMLFormElement) => {
    const code = ((new FormData(form).get('code') as string) ?? '').trim();
    if (!CODE_RE.test(code)) {
      setError({
        ok: false,
        title: 'Invalid code',
        message: 'Le code contient exactement 6 chiffres.',
      });
      return;
    }

    setPending(true);
    setError(undefined);
    const result = await verifyTotpTwoFactor(code);
    setPending(false);

    if (result.ok) navigate('/');
    else setError(result);
  };

  return (
    <>
      <Title>Log in - FT_TRANSCENDENCE</Title>
      <ArenaBackground />
      <AuthCard
        mode="login"
        error={error()}
        notice={
          twoFactor() === 'totp'
            ? TOTP_REQUIRED
            : twoFactor()
              ? TWO_FACTOR_SENT
              : search.reset === 'done'
                ? RESET_DONE
                : undefined
        }
      >
        <Show
          when={!twoFactor()}
          fallback={
            <Show
              when={twoFactor() === 'totp'}
              fallback={
                <div class="mt-space-lg space-y-space-md text-center">
                  <span
                    class="material-symbols-outlined text-5xl text-accent-primary text-glow-cyan"
                    aria-hidden="true"
                  >
                    mark_email_unread
                  </span>
                  <p class="font-body-sm text-body-sm text-text-secondary">
                    Pas reçu ? Vérifie tes spams, ou reconnecte-toi pour
                    recevoir un nouveau lien.
                  </p>
                  <Button
                    type="button"
                    variant="outline"
                    class="w-full"
                    onClick={backToLogin}
                  >
                    ← Retour à la connexion
                  </Button>
                </div>
              }
            >
              {/* novalidate : le format du code est vérifié dans verifyCode */}
              <form
                novalidate
                class="mt-space-lg space-y-space-md"
                aria-label="Authenticator code"
                onSubmit={(event) => {
                  event.preventDefault();
                  void verifyCode(event.currentTarget);
                }}
              >
                <label class="block" for="totp-code">
                  <span class={FIELD_LABEL}>
                    CODE D'AUTHENTIFICATION
                    <span class="font-label-data text-label-data text-text-muted">
                      6 CHIFFRES
                    </span>
                  </span>
                  <Input
                    id="totp-code"
                    name="code"
                    inputmode="numeric"
                    autocomplete="one-time-code"
                    maxlength={6}
                    placeholder="123456"
                  />
                </label>
                <Button
                  type="submit"
                  size="lg"
                  class="w-full tracking-[0.1em]"
                  disabled={pending()}
                >
                  {pending() ? 'Vérification…' : '◎ Verify code'}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  class="w-full"
                  disabled={pending()}
                  onClick={backToLogin}
                >
                  ← Retour à la connexion
                </Button>
              </form>
            </Show>
          }
        >
          {/* novalidate empêche l'infobulle invisible du navigateur */}
          <form
            novalidate
            class="mt-space-lg space-y-space-md"
            onSubmit={(event) => {
              event.preventDefault();
              void submit(event.currentTarget);
            }}
          >
            <label class="block" for="email">
              <span class={FIELD_LABEL}>
                EMAIL DU PILOTE
                <span class="text-[10px] text-accent-primary font-mono font-bold tracking-wider">
                  [ PAS DE CALL-SIGN ]
                </span>
              </span>
              <Input
                id="email"
                name="email"
                type="text"
                required
                autocomplete="email"
                value={emailValue()}
                onInput={(e) => setEmailValue(e.currentTarget.value)}
                placeholder="pilote@example.com"
                class={{
                  'border-accent-secondary shadow-glow-magenta-sm': Boolean(
                    error()?.title?.includes('EMAIL'),
                  ),
                }}
              />
            </label>

            <label class="block" for="password">
              <span class={FIELD_LABEL}>
                PASSWORD
                <Kbd variant="outline" size="sm">
                  ENTER
                </Kbd>
              </span>
              <PasswordInput
                id="password"
                name="password"
                required
                autocomplete="current-password"
                placeholder="••••••••••"
              />
            </label>
            <p class="-mt-space-sm text-right">
              <a
                href="/forgot-password"
                class="font-label-data text-label-data text-accent-primary underline-offset-4 hover:underline"
              >
                Mot de passe oublié ?
              </a>
            </p>

            <div class="flex items-center gap-2 font-label-data text-label-data text-text-secondary">
              <Switch
                aria-labelledby="staySignedInLabel"
                checked={staySignedIn()}
                onCheckedChange={setStaySignedIn}
              />
              <span id="staySignedInLabel">Stay signed in</span>
            </div>

            <Button
              type="submit"
              size="lg"
              class="w-full tracking-[0.1em]"
              disabled={pending()}
            >
              {pending() ? 'Authentification…' : '◎ Deploy in Arena'}
            </Button>
          </form>
        </Show>
      </AuthCard>
    </>
  );
}
