import { type Component, createSignal, Show } from 'solid-js';

import { Button, Input } from '~/components/ui';
import {
  type AuthUser,
  confirmEmailChange,
  requestEmailChange,
  updateProfile,
  USERNAME_PATTERN,
} from '~/lib/auth';

import { type Feedback, FIELD_LABEL, FormFeedback, text } from './form';

const USERNAME_RE = new RegExp(`^${USERNAME_PATTERN}$`);
const CODE_RE = /^\d{6}$/;

export type ProfileFormProps = { user: AuthUser };

// Onglet OPERATOR : call-sign et email du compte (PATCH /api/auth/me).
// Le call-sign change tout de suite. L'email ne change qu'avec le code envoyé
// à la nouvelle adresse : l'ancienne reste active d'ici là.
// Le call-sign part en premier, dans sa propre requête : le backend envoie le
// code avant de vérifier le call-sign, un call-sign déjà pris enverrait sinon
// un mail pour rien.
export const ProfileForm: Component<ProfileFormProps> = (props) => {
  const [feedback, setFeedback] = createSignal<Feedback>();
  const [pending, setPending] = createSignal(false);
  // Nouvelle adresse qui attend son code.
  const [newEmail, setNewEmail] = createSignal<string>();

  // done rappelle ce qui a déjà changé (le call-sign) dans le même envoi.
  const changeEmail = async (email: string, done: string) => {
    const result = await requestEmailChange(email);
    if (!result.ok) {
      setFeedback({
        kind: 'error',
        title: result.title,
        message: done + result.message,
      });
      return;
    }
    if (!result.pending) {
      setNewEmail(undefined);
      setFeedback({
        kind: 'success',
        title: 'Profile updated',
        message: `${done}Ton email est maintenant ${email}.`,
      });
      return;
    }
    setNewEmail(email);
    setFeedback({
      kind: 'info',
      title: 'Code sent',
      message: `${done}Un code à 6 chiffres a été envoyé à ${email}. Il est valable 10 minutes : ton email actuel reste actif d'ici là.`,
    });
  };

  const submit = async (form: HTMLFormElement) => {
    const data = new FormData(form);
    const username = text(data.get('username')).trim();
    // Le backend normalise l'email en minuscules : on compare sur cette base.
    const email = text(data.get('email')).trim().toLowerCase();

    if (!USERNAME_RE.test(username)) {
      setFeedback({
        kind: 'error',
        title: 'Invalid call-sign',
        message: '3 à 30 caractères : lettres, chiffres et _ uniquement.',
      });
      return;
    }
    if (!email.includes('@')) {
      setFeedback({
        kind: 'error',
        title: 'Invalid email',
        message: 'Saisis une adresse email complète.',
      });
      return;
    }

    const usernameChanged = username !== props.user.username;
    const emailChanged = email !== props.user.email;
    if (!usernameChanged && !emailChanged) {
      setFeedback({
        kind: 'info',
        title: 'Nothing to update',
        message: 'Aucune modification détectée.',
      });
      return;
    }

    setPending(true);
    setFeedback(undefined);
    let done = '';
    if (usernameChanged) {
      const result = await updateProfile({ username });
      if (!result.ok) {
        setPending(false);
        setFeedback({
          kind: 'error',
          title: result.title,
          message: result.message,
        });
        return;
      }
      done = 'Call-sign mis à jour. ';
    }
    if (emailChanged) {
      await changeEmail(email, done);
    } else {
      setFeedback({
        kind: 'success',
        title: 'Profile updated',
        message: 'Ton call-sign a été mis à jour.',
      });
    }
    setPending(false);
  };

  const confirm = async (form: HTMLFormElement) => {
    const email = newEmail();
    if (!email) return;
    const code = text(new FormData(form).get('code')).trim();
    if (!CODE_RE.test(code)) {
      setFeedback({
        kind: 'error',
        title: 'Invalid code',
        message: 'Le code contient exactement 6 chiffres.',
      });
      return;
    }
    setPending(true);
    setFeedback(undefined);
    const result = await confirmEmailChange(code);
    setPending(false);
    if (!result.ok) {
      setFeedback({
        kind: 'error',
        title: result.title,
        message: result.message,
      });
      return;
    }
    setNewEmail(undefined);
    setFeedback({
      kind: 'success',
      title: 'Email updated',
      message: `Ton email est maintenant ${email}.`,
    });
  };

  // Renvoie un code à la même adresse : le backend remplace l'ancien code.
  const resend = async () => {
    const email = newEmail();
    if (!email) return;
    setPending(true);
    setFeedback(undefined);
    await changeEmail(email, '');
    setPending(false);
  };

  return (
    <div class="space-y-space-md">
      <form
        novalidate
        class="space-y-space-md"
        onSubmit={(event) => {
          event.preventDefault();
          void submit(event.currentTarget);
        }}
      >
        <FormFeedback feedback={feedback()} />

        <label class="block" for="profile-username">
          <span class={FIELD_LABEL}>
            CALL-SIGN
            <span class="font-label-data text-label-data text-text-muted">
              3-30 · a-z A-Z 0-9 _
            </span>
          </span>
          <Input
            id="profile-username"
            name="username"
            value={props.user.username}
            minlength={3}
            maxlength={30}
            autocomplete="username"
          />
        </label>

        <label class="block" for="profile-email">
          <span class={FIELD_LABEL}>EMAIL</span>
          <Input
            id="profile-email"
            name="email"
            type="email"
            value={props.user.email}
            autocomplete="email"
          />
        </label>

        <Button
          type="submit"
          size="lg"
          class="w-full tracking-[0.1em]"
          disabled={pending()}
        >
          {pending() ? 'Updating…' : '◎ Update profile'}
        </Button>
      </form>

      <Show when={newEmail()}>
        <form
          novalidate
          class="space-y-space-md rounded-md border border-accent-primary/40 bg-surface-1 p-space-md"
          aria-label="Confirm the new email"
          onSubmit={(event) => {
            event.preventDefault();
            void confirm(event.currentTarget);
          }}
        >
          <label class="block" for="new-email-code">
            <span class={FIELD_LABEL}>
              CODE DU NOUVEL EMAIL
              <span class="font-label-data text-label-data text-text-muted">
                6 CHIFFRES
              </span>
            </span>
            <Input
              id="new-email-code"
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
            {pending() ? 'Verifying…' : '◎ Confirm new email'}
          </Button>
          <div class="flex flex-wrap justify-between gap-space-sm">
            <Button
              type="button"
              variant="link"
              disabled={pending()}
              onClick={() => void resend()}
            >
              Renvoyer un code
            </Button>
            <Button
              type="button"
              variant="link"
              disabled={pending()}
              onClick={() => {
                setNewEmail(undefined);
                setFeedback(undefined);
              }}
            >
              Garder l'ancien email
            </Button>
          </div>
        </form>
      </Show>
    </div>
  );
};
