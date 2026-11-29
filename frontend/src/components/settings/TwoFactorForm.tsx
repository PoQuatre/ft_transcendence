import { type Component, createSignal, onSettled, Show } from 'solid-js';

import { Switch } from '~/components/ui';
import {
  type AuthUser,
  getEmailTwoFactor,
  setEmailTwoFactor,
} from '~/lib/auth';

import { type Feedback, FIELD_LABEL, FormFeedback } from './form';

export type TwoFactorFormProps = { user: AuthUser };

// Onglet OPERATOR : double authentification par email. Une fois activée, la
// connexion envoie un lien par mail au lieu d'ouvrir la session tout de suite.
export const TwoFactorForm: Component<TwoFactorFormProps> = (props) => {
  const [feedback, setFeedback] = createSignal<Feedback>();
  const [pending, setPending] = createSignal(false);
  // État lu sur GET /api/auth/2fa, puis le dernier choix enregistré.
  const [enabled, setEnabled] = createSignal(false);
  const verified = () => props.user.verified !== false;

  onSettled(() => {
    // La route est réservée aux emails vérifiés : sinon l'option reste éteinte.
    if (!verified()) return;
    void getEmailTwoFactor().then((result) => {
      if (result.ok) setEnabled(result.enabled);
    });
  });

  const toggle = async (next: boolean) => {
    setPending(true);
    setFeedback(undefined);
    const result = await setEmailTwoFactor(next);
    setPending(false);
    if (!result.ok) {
      setFeedback({
        kind: 'error',
        title: result.title,
        message: result.message,
      });
      return;
    }
    setEnabled(next);
    setFeedback({
      kind: 'success',
      title: next ? '2FA enabled' : '2FA disabled',
      message: next
        ? `À la prochaine connexion, un lien sera envoyé à ${props.user.email}.`
        : 'La connexion ne demande plus que ton mot de passe.',
    });
  };

  return (
    <section class="space-y-space-md" aria-labelledby="two-factor-title">
      <div class={FIELD_LABEL}>
        <span id="two-factor-title">TWO-FACTOR AUTHENTICATION</span>
      </div>
      <FormFeedback feedback={feedback()} />
      <div class="flex items-center justify-between gap-space-md rounded-md border border-border-subtle/85 bg-surface-1 p-space-md">
        <div>
          <p
            id="two-factor-email-label"
            class="font-label-mono-caps text-label-mono-caps text-text-primary"
          >
            EMAIL LINK
          </p>
          <p class="mt-space-xs font-body-sm text-body-sm text-text-secondary">
            À chaque connexion, un lien valable 10 minutes est envoyé sur ton
            email.
          </p>
          <Show when={!verified()}>
            <p class="mt-space-xs font-body-sm text-body-sm text-warning-foreground">
              Vérifie ton email pour activer cette option.
            </p>
          </Show>
        </div>
        <Switch
          aria-labelledby="two-factor-email-label"
          checked={enabled()}
          disabled={pending() || (!enabled() && !verified())}
          onCheckedChange={(next) => void toggle(next)}
        />
      </div>
    </section>
  );
};
