import { type Component, createSignal, Show } from 'solid-js';

import {
  Button,
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  QrCode,
  Switch,
} from '~/components/ui';
import {
  type AuthResult,
  confirmTotp,
  disableTotp,
  setupTotp,
  type TotpSecret,
} from '~/lib/auth';

import { type Feedback, FIELD_LABEL, FormFeedback, text } from './form';

const CODE_RE = /^\d{6}$/;

export type TotpSetupProps = {
  enabled: boolean;
  verified: boolean;
  // À l'ouverture de la fenêtre : efface le dernier message de la section.
  onStart: () => void;
  // Une fois le choix enregistré par le backend.
  onChange: (enabled: boolean, feedback: Feedback) => void;
};

// Ligne AUTHENTICATOR APP de la double authentification.
// Activer : POST setup renvoie un secret affiché en QR code, puis le premier
// code de l'application le confirme. Tant qu'il n'est pas confirmé, la
// connexion ne demande rien de plus.
// Couper : DELETE après confirmation (le backend ne demande pas de mot de passe).
export const TotpSetup: Component<TotpSetupProps> = (props) => {
  const [step, setStep] = createSignal<'enable' | 'disable'>();
  const [secret, setSecret] = createSignal<TotpSecret>();
  const [loading, setLoading] = createSignal(false);
  const [pending, setPending] = createSignal(false);
  const [dialogFeedback, setDialogFeedback] = createSignal<Feedback>();

  const fail = (result: Extract<AuthResult, { ok: false }>) =>
    setDialogFeedback({
      kind: 'error',
      title: result.title,
      message: result.message,
    });

  // Après un succès on appelle reset() et pas close() : juste après
  // setPending(false), pending() vaut encore true (Solid 2 applique les
  // écritures à la fin du tour), et close() ne fermerait rien.
  const reset = () => {
    setStep(undefined);
    setSecret(undefined);
    setDialogFeedback(undefined);
  };

  // Échap, clic à côté ou Cancel : rien pendant l'enregistrement.
  const close = () => {
    if (!pending()) reset();
  };

  const open = async (next: boolean) => {
    props.onStart();
    setSecret(undefined);
    setDialogFeedback(undefined);
    setStep(next ? 'enable' : 'disable');
    if (!next) return;

    setLoading(true);
    const result = await setupTotp();
    setLoading(false);
    // Fenêtre fermée pendant la requête : le secret reste inactif.
    if (step() !== 'enable') return;
    if (result.ok) setSecret({ secret: result.secret, url: result.url });
    else fail(result);
  };

  const enable = async (form: HTMLFormElement) => {
    if (!secret()) return;
    const code = text(new FormData(form).get('code')).trim();
    if (!CODE_RE.test(code)) {
      setDialogFeedback({
        kind: 'error',
        title: 'Invalid code',
        message: 'Le code contient exactement 6 chiffres.',
      });
      return;
    }
    setPending(true);
    setDialogFeedback(undefined);
    const result = await confirmTotp(code);
    setPending(false);
    if (!result.ok) {
      fail(result);
      return;
    }
    reset();
    props.onChange(true, {
      kind: 'success',
      title: 'Authenticator enabled',
      message:
        'À la prochaine connexion, entre le code de ton application après ton mot de passe.',
    });
  };

  const disable = async () => {
    setPending(true);
    setDialogFeedback(undefined);
    const result = await disableTotp();
    setPending(false);
    if (!result.ok) {
      fail(result);
      return;
    }
    reset();
    props.onChange(false, {
      kind: 'success',
      title: 'Authenticator disabled',
      message: 'La connexion ne demande plus le code de ton application.',
    });
  };

  return (
    <>
      <div class="flex items-center justify-between gap-space-md rounded-md border border-border-subtle/85 bg-surface-1 p-space-md">
        <div>
          <p
            id="two-factor-totp-label"
            class="font-label-mono-caps text-label-mono-caps text-text-primary"
          >
            AUTHENTICATOR APP
          </p>
          <p class="mt-space-xs font-body-sm text-body-sm text-text-secondary">
            À chaque connexion, le code à 6 chiffres de ton application
            d'authentification (Google Authenticator, Authy…) est demandé.
          </p>
          <Show when={!props.verified}>
            <p class="mt-space-xs font-body-sm text-body-sm text-warning-foreground">
              Vérifie ton email pour activer cette option.
            </p>
          </Show>
        </div>
        <Switch
          aria-labelledby="two-factor-totp-label"
          checked={props.enabled}
          disabled={
            pending() || loading() || (!props.enabled && !props.verified)
          }
          onCheckedChange={(next) => void open(next)}
        />
      </div>

      <Dialog
        open={step() !== undefined}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        labelledBy="totp-dialog-title"
      >
        <form
          novalidate
          onSubmit={(event) => {
            event.preventDefault();
            if (step() === 'enable') void enable(event.currentTarget);
            else void disable();
          }}
        >
          <DialogHeader>
            <DialogTitle id="totp-dialog-title">
              {step() === 'enable'
                ? 'Enable authenticator app'
                : 'Disable authenticator app'}
            </DialogTitle>
            <DialogDescription>
              {step() === 'enable'
                ? "Scanne ce QR code avec ton application d'authentification, puis entre le code à 6 chiffres qu'elle affiche."
                : 'La connexion ne demandera plus le code de ton application. Pour la réactiver, il faudra scanner un nouveau QR code.'}
            </DialogDescription>
          </DialogHeader>

          <div class="space-y-space-md py-space-md">
            <FormFeedback feedback={dialogFeedback()} />
            <Show when={loading()}>
              <p class="text-center font-body-sm text-body-sm text-text-muted">
                Génération du QR code…
              </p>
            </Show>
            <Show when={step() === 'enable' && secret()}>
              {(setup) => (
                <>
                  <QrCode
                    value={setup().url}
                    label="QR code for the authenticator app"
                    class="mx-auto size-48 rounded-sm"
                  />
                  <div class="text-center">
                    <p class="font-body-sm text-body-sm text-text-secondary">
                      Pas de caméra ? Saisis cette clé dans l'application :
                    </p>
                    <code
                      id="totp-secret"
                      class="mt-space-xs block select-all break-all font-mono text-text-primary"
                    >
                      {setup().secret}
                    </code>
                  </div>
                  <label class="block" for="totp-setup-code">
                    <span class={FIELD_LABEL}>
                      CODE DE L'APPLICATION
                      <span class="font-label-data text-label-data text-text-muted">
                        6 CHIFFRES
                      </span>
                    </span>
                    <Input
                      id="totp-setup-code"
                      name="code"
                      inputmode="numeric"
                      autocomplete="one-time-code"
                      maxlength={6}
                      placeholder="123456"
                    />
                  </label>
                </>
              )}
            </Show>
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
              variant={step() === 'enable' ? 'cyan' : 'destructive'}
              disabled={pending() || (step() === 'enable' && !secret())}
            >
              {pending()
                ? 'Saving…'
                : step() === 'enable'
                  ? 'Enable app'
                  : 'Disable app'}
            </Button>
          </DialogFooter>
        </form>
      </Dialog>
    </>
  );
};
