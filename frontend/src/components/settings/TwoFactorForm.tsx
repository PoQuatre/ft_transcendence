import { type Component, createSignal, onSettled, Show } from 'solid-js';

import {
  Button,
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  PasswordInput,
  Switch,
} from '~/components/ui';
import { type AuthUser, getTwoFactor, setEmailTwoFactor } from '~/lib/auth';

import { type Feedback, FIELD_LABEL, FormFeedback, text } from './form';
import { TotpSetup } from './TotpSetup';

export type TwoFactorFormProps = { user: AuthUser };

// Onglet OPERATOR : double authentification.
// EMAIL LINK : la connexion envoie un lien par mail au lieu d'ouvrir la
// session tout de suite. L'activer ou la couper demande le mot de passe.
// AUTHENTICATOR APP (TotpSetup) : la connexion demande le code de
// l'application. Si les deux sont actives, le backend demande le code.
export const TwoFactorForm: Component<TwoFactorFormProps> = (props) => {
  const [feedback, setFeedback] = createSignal<Feedback>();
  const [dialogFeedback, setDialogFeedback] = createSignal<Feedback>();
  const [pending, setPending] = createSignal(false);
  // État lu sur GET /api/auth/2fa, puis le dernier choix enregistré.
  const [enabled, setEnabled] = createSignal(false);
  const [totpEnabled, setTotpEnabled] = createSignal(false);
  // Choix qui attend le mot de passe : true pour activer, false pour couper.
  const [asking, setAsking] = createSignal<boolean>();
  const verified = () => props.user.verified !== false;

  onSettled(() => {
    // La route est réservée aux emails vérifiés : sinon l'option reste éteinte.
    if (!verified()) return;
    void getTwoFactor().then((result) => {
      if (!result.ok) return;
      setEnabled(result.email);
      setTotpEnabled(result.totp);
    });
  });

  const close = () => {
    if (pending()) return;
    setAsking(undefined);
    setDialogFeedback(undefined);
  };

  const confirm = async (form: HTMLFormElement) => {
    const next = asking();
    if (next === undefined) return;
    const password = text(new FormData(form).get('two-factor-password'));
    if (!password) {
      setDialogFeedback({
        kind: 'error',
        title: 'Password required',
        message: 'Saisis ton mot de passe pour confirmer.',
      });
      return;
    }
    setPending(true);
    setDialogFeedback(undefined);
    const result = await setEmailTwoFactor(next, password);
    setPending(false);
    if (!result.ok) {
      setDialogFeedback({
        kind: 'error',
        title: result.title,
        message: result.message,
      });
      return;
    }
    setAsking(undefined);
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
          onCheckedChange={(next) => {
            setFeedback(undefined);
            setAsking(next);
          }}
        />
      </div>
      <TotpSetup
        enabled={totpEnabled()}
        verified={verified()}
        onStart={() => setFeedback(undefined)}
        onChange={(next, result) => {
          setTotpEnabled(next);
          setFeedback(result);
        }}
      />
      <Show when={enabled() && totpEnabled()}>
        <p class="font-body-sm text-body-sm text-text-muted">
          Les deux options sont actives : la connexion demande le code de
          l'application, pas le lien par mail.
        </p>
      </Show>

      <Dialog
        open={asking() !== undefined}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        labelledBy="two-factor-dialog-title"
      >
        <form
          novalidate
          onSubmit={(event) => {
            event.preventDefault();
            void confirm(event.currentTarget);
          }}
        >
          <DialogHeader>
            <DialogTitle id="two-factor-dialog-title">
              {asking()
                ? 'Enable two-factor login'
                : 'Disable two-factor login'}
            </DialogTitle>
            <DialogDescription>
              {asking()
                ? `Chaque connexion enverra un lien à ${props.user.email}. Saisis ton mot de passe pour confirmer.`
                : 'La connexion ne demandera plus que ton mot de passe. Saisis-le pour confirmer.'}
            </DialogDescription>
          </DialogHeader>

          <div class="space-y-space-md py-space-md">
            <FormFeedback feedback={dialogFeedback()} />
            <label class="block" for="two-factor-password">
              <span class={FIELD_LABEL}>PASSWORD</span>
              <PasswordInput
                id="two-factor-password"
                name="two-factor-password"
                autocomplete="current-password"
                placeholder="••••••••••"
              />
            </label>
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              disabled={pending()}
              onClick={close}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              variant={asking() ? 'cyan' : 'destructive'}
              disabled={pending()}
            >
              {pending() ? 'Saving…' : asking() ? 'Enable 2FA' : 'Disable 2FA'}
            </Button>
          </DialogFooter>
        </form>
      </Dialog>
    </section>
  );
};
