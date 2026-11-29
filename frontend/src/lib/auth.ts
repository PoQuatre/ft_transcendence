// Appels /api/auth/* et traduction des erreurs du backend (backend/internal/auth).

export type AuthResult =
  | { ok: true }
  | { ok: false; title: string; message: string };

export type LoginPayload = {
  email: string;
  password: string;
  staySignedIn?: boolean;
};
export type SignupPayload = LoginPayload & { username: string };
export type ProfilePayload = { username?: string; email?: string };
export type PasswordPayload = { currentPassword: string; newPassword: string };
export type ResetPayload = { password: string; token: string };

// Règles de backend/internal/helpers/validator.go (password_complexity).
export const PASSWORD_RULES = [
  {
    id: 'len',
    label: '10-72 CARACTÈRES',
    test: (p: string) => p.length >= 10 && p.length <= 72,
  },
  { id: 'upper', label: 'UNE MAJUSCULE', test: (p: string) => /[A-Z]/.test(p) },
  { id: 'lower', label: 'UNE MINUSCULE', test: (p: string) => /[a-z]/.test(p) },
  { id: 'digit', label: 'UN CHIFFRE', test: (p: string) => /[0-9]/.test(p) },
  {
    id: 'special',
    label: 'UN CARACTÈRE SPÉCIAL',
    test: (p: string) => /[^A-Za-z0-9]/.test(p),
  },
] as const;

export const USERNAME_PATTERN = '[A-Za-z0-9_]{3,30}';

async function readMessage(res: Response): Promise<string> {
  try {
    const body: unknown = await res.json();
    if (
      body &&
      typeof body === 'object' &&
      'message' in body &&
      typeof body.message === 'string'
    ) {
      return body.message;
    }
  } catch {
    // Corps vide ou non JSON.
  }
  return '';
}

function toError(
  status: number,
  message: string,
): Extract<AuthResult, { ok: false }> {
  switch (message) {
    case 'invalid email or password':
      return {
        ok: false,
        title: 'Access denied',
        message: 'Email ou mot de passe invalide.',
      };
    case 'already logged in':
      return {
        ok: false,
        title: 'Already online',
        message: 'Tu es déjà connecté.',
      };
    case 'username already used':
      return {
        ok: false,
        title: 'Call-sign taken',
        message: "Ce nom d'utilisateur est déjà enregistré.",
      };
    case 'email already used':
      return {
        ok: false,
        title: 'Email taken',
        message: 'Cet email est déjà utilisé.',
      };
    case 'email or username already used':
      return {
        ok: false,
        title: 'Already enlisted',
        message: 'Cet email ou ce nom est déjà utilisé.',
      };
    case 'email already verified':
      return {
        ok: false,
        title: 'Already verified',
        message: 'Ton email est déjà vérifié.',
      };
    case 'invalid code':
      return {
        ok: false,
        title: 'Invalid code',
        message: 'Code incorrect, vérifie le mail reçu.',
      };
    case 'timeout':
      return {
        ok: false,
        title: 'Code expired',
        message: 'Code expiré, demande-en un nouveau.',
      };
    case 'mails are disabled':
      return {
        ok: false,
        title: 'Mail offline',
        message: "L'envoi d'emails est désactivé sur ce serveur.",
      };
    case 'invalid password':
      return {
        ok: false,
        title: 'Access denied',
        message: 'Mot de passe actuel incorrect.',
      };
    case 'user not found':
      return {
        ok: false,
        title: 'Unknown pilot',
        message: 'Aucun pilote avec ce call-sign.',
      };
    case 'request already exists':
      return {
        ok: false,
        title: 'Already requested',
        message: 'Une demande est déjà en attente avec ce pilote.',
      };
    case 'already friends':
      return {
        ok: false,
        title: 'Already friends',
        message: 'Vous êtes déjà amis.',
      };
    case 'friend request not found':
      return {
        ok: false,
        title: 'Request gone',
        message: "Cette demande n'existe plus.",
      };
    case 'friend not found':
    case 'user not in your friends list':
      return {
        ok: false,
        title: 'Not a friend',
        message: "Ce pilote n'est plus dans tes amis.",
      };
    case 'message too long':
      return {
        ok: false,
        title: 'Message too long',
        message: 'Ton message dépasse 140 caractères.',
      };
    case 'empty message':
      return {
        ok: false,
        title: 'Empty message',
        message: "Écris quelque chose avant d'envoyer.",
      };
    case 'you need to verify your mail':
      return {
        ok: false,
        title: 'Email not verified',
        message: 'Vérifie ton email dans les settings pour utiliser les amis.',
      };
    case 'no pending 2fa login':
      return {
        ok: false,
        title: 'Link expired',
        message:
          "Ce lien ne marche que dans le navigateur où tu t'es connecté, pendant 10 minutes. Reconnecte-toi pour en recevoir un nouveau.",
      };
    case 'token does not match pending session':
      return {
        ok: false,
        title: 'Wrong link',
        message:
          'Ce lien correspond à une autre connexion. Ouvre le dernier mail reçu ou reconnecte-toi.',
      };
    case 'email not validated':
      return {
        ok: false,
        title: 'Email not verified',
        message:
          "Vérifie ton email avant d'activer la double authentification.",
      };
    case 'user does not exist':
      return {
        ok: false,
        title: 'No pending code',
        message: 'Aucun code en attente : demande-en un nouveau.',
      };
    case 'no pending 2fa session':
    case 'invalid pending 2fa session':
      return {
        ok: false,
        title: 'Login expired',
        message:
          'La connexion en attente a expiré (10 minutes) ou a été ouverte dans un autre navigateur. Reconnecte-toi.',
      };
    case 'code must be 6 digits':
      return {
        ok: false,
        title: 'Invalid code',
        message: 'Le code contient exactement 6 chiffres.',
      };
    case 'invalid or expired token':
    case 'token expired':
      return {
        ok: false,
        title: 'Link expired',
        message: 'Ce lien est invalide ou a expiré. Demande un nouveau lien.',
      };
    default:
      if (status === 400) {
        return {
          ok: false,
          title: 'Invalid data',
          message: 'Vérifie les champs du formulaire.',
        };
      }
      if (status === 401) {
        return {
          ok: false,
          title: 'Access denied',
          message: 'Session expirée, reconnecte-toi.',
        };
      }
      // Route pas encore implémentée côté backend.
      if (status === 404 || status === 405) {
        return {
          ok: false,
          title: 'Module offline',
          message: "Cette fonction n'est pas encore disponible côté serveur.",
        };
      }
      return {
        ok: false,
        title: 'Uplink lost',
        message: 'Erreur serveur, réessaie plus tard.',
      };
  }
}

import { createRoot, createSignal, onSettled } from 'solid-js';

// verified : absent tant que le backend ne gère pas la vérification d'email.
export type AuthUser = {
  id: string;
  username: string;
  email: string;
  verified?: boolean;
};

// 1. Signal d'état global accessible par toute l'application (Header, Lobby, etc.)
// undefined : session pas encore vérifiée (SSR, ou getMe() en cours).
// null : vérifiée, personne n'est connecté.
// Relire le même compte ne notifie rien : sinon chaque erreur d'API, qui
// relance /api/auth/me, réveillait les effets qui suivent currentUser.
const sameUser = (
  a: AuthUser | null | undefined,
  b: AuthUser | null | undefined,
) =>
  a === b ||
  (!!a &&
    !!b &&
    a.id === b.id &&
    a.username === b.username &&
    a.email === b.email &&
    a.verified === b.verified);

export const [currentUser, setCurrentUser] = createRoot(() =>
  createSignal<AuthUser | null | undefined>(undefined, { equals: sameUser }),
);

// currentUser() vu par une page rendue côté serveur. Le serveur ne connaît pas
// la session (undefined), mais le getMe() du header peut se terminer pendant
// le chargement du code de la page : à l'hydratation, le client rendrait un
// autre contenu que le HTML du serveur, qui resterait affiché (« Hydration
// key miss »). On renvoie donc undefined jusqu'à la fin de l'hydratation,
// puis la vraie valeur. À appeler dans un composant.
export function useSessionUser() {
  const [hydrated, setHydrated] = createSignal(false);
  onSettled(() => {
    setHydrated(true);
  });
  return () => (hydrated() ? currentUser() : undefined);
}

type Method = 'POST' | 'PATCH' | 'PUT' | 'DELETE';

// Réponse brute du backend, ou null si le serveur est injoignable.
type Reply = { ok: boolean; status: number; message: string };

async function call(
  method: Method,
  path: string,
  payload: object,
): Promise<Reply | null> {
  try {
    const res = await fetch(path, {
      method,
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include', // Envoie et reçoit les cookies de session
      body: JSON.stringify(payload),
    });
    if (res.ok) return { ok: true, status: res.status, message: '' };
    return { ok: false, status: res.status, message: await readMessage(res) };
  } catch {
    return null;
  }
}

const UPLINK_LOST: Extract<AuthResult, { ok: false }> = {
  ok: false,
  title: 'Uplink lost',
  message: 'Impossible de joindre le serveur.',
};

function toResult(reply: Reply | null): AuthResult {
  if (!reply) return UPLINK_LOST;
  return reply.ok ? { ok: true } : toError(reply.status, reply.message);
}

async function send(
  method: Method,
  path: string,
  payload: object,
): Promise<AuthResult> {
  return toResult(await call(method, path, payload));
}

const post = (path: string, payload: object) => send('POST', path, payload);

// Revérifie la session après l'échec d'une action réservée aux connectés.
// Si le backend l'a perdue (redémarrage, expiration), /me répond 401 et
// currentUser repasse à null : le header affiche LOG IN et les pages
// protégées renvoient au login. Serveur injoignable : on garde l'état connu.
async function refreshSession(): Promise<void> {
  try {
    const res = await fetch('/api/auth/me', { credentials: 'include' });
    if (res.status === 401) setCurrentUser(null);
    else if (res.ok) setCurrentUser((await res.json()) as AuthUser);
  } catch {
    // Hors ligne : rien ne prouve que la session est perdue.
  }
}

export async function sendAuthenticated(
  method: Method,
  path: string,
  payload: object,
): Promise<AuthResult> {
  const result = await send(method, path, payload);
  if (!result.ok) await refreshSession();
  return result;
}

// Comme sendAuthenticated, mais renvoie aussi le corps JSON de la réponse
// (null pour un 204).
export async function requestAuthenticated(
  method: 'GET' | Method,
  path: string,
  payload?: object,
): Promise<{ ok: true; data: unknown } | Extract<AuthResult, { ok: false }>> {
  try {
    const res = await fetch(path, {
      method,
      credentials: 'include',
      ...(payload && {
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      }),
    });
    if (res.ok) {
      return { ok: true, data: res.status === 204 ? null : await res.json() };
    }
    const error = toError(res.status, await readMessage(res));
    await refreshSession();
    return error;
  } catch {
    return UPLINK_LOST;
  }
}

export const getAuthenticated = (path: string) =>
  requestAuthenticated('GET', path);

// 2. Récupération du profil connecté via /api/auth/me
export async function getMe(): Promise<AuthUser | null> {
  try {
    const res = await fetch('/api/auth/me', {
      credentials: 'include',
    });
    if (res.ok) {
      const user = (await res.json()) as AuthUser;
      setCurrentUser(user); // Met à jour le signal global
      return user;
    }
  } catch {
    // Non connecté ou indisponible
  }
  setCurrentUser(null);
  return null;
}

// twoFactor : le mot de passe est bon mais la connexion attend la 2FA
// (method "email" : un lien de connexion vient d'être envoyé par mail ;
// "totp" : le code de l'application d'authentification est demandé).
export type LoginResult =
  | { ok: true; twoFactor?: string }
  | Extract<AuthResult, { ok: false }>;

// 3. Login : POST /api/auth/login -> 200 { message, 2fa_required, method? }.
// Sans 2FA, la session est ouverte : on synchronise currentUser tout de suite.
export async function login(payload: LoginPayload): Promise<LoginResult> {
  let res: Response;
  try {
    res = await fetch('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify(payload),
    });
  } catch {
    return UPLINK_LOST;
  }
  if (!res.ok) return toError(res.status, await readMessage(res));

  let body: unknown;
  try {
    body = await res.json();
  } catch {
    body = undefined;
  }
  if (
    body &&
    typeof body === 'object' &&
    '2fa_required' in body &&
    body['2fa_required'] === true
  ) {
    const method =
      'method' in body && typeof body.method === 'string'
        ? body.method
        : 'email';
    return { ok: true, twoFactor: method };
  }
  await getMe();
  return { ok: true };
}

// Lien magique de la 2FA par email (/2fa/verify?token=…) :
// POST /api/auth/2fa/email/verify { token } -> 200 et la session est ouverte,
// 401 "no pending 2fa login" si le lien est ouvert dans un autre navigateur
// ou après les 10 minutes de la connexion en attente.
export async function verifyEmailTwoFactor(token: string): Promise<AuthResult> {
  const result = await post('/api/auth/2fa/email/verify', { token });
  if (result.ok) await getMe();
  return result;
}

const WRONG_TOTP_CODE: Extract<AuthResult, { ok: false }> = {
  ok: false,
  title: 'Invalid code',
  message:
    "Code incorrect : entre celui que ton application d'authentification affiche en ce moment.",
};

// Connexion avec la 2FA TOTP : POST /api/auth/2fa/totp/verify { code } -> 200
// et la session est ouverte. Un code faux répond 400 "invalid email or
// password" (même erreur que le login), traduite ici en code incorrect.
// 401 "no pending 2fa session" après les 10 minutes de la connexion en attente.
export async function verifyTotpTwoFactor(code: string): Promise<AuthResult> {
  const reply = await call('POST', '/api/auth/2fa/totp/verify', { code });
  if (reply?.message === 'invalid email or password') return WRONG_TOTP_CODE;
  const result = toResult(reply);
  if (result.ok) await getMe();
  return result;
}

const WRONG_PASSWORD: Extract<AuthResult, { ok: false }> = {
  ok: false,
  title: 'Wrong password',
  message: 'Mot de passe incorrect.',
};

// GET /api/auth/2fa -> 200 { email_enabled, totp_enabled, web_authn }
// (réservé aux comptes dont l'email est vérifié).
export type TwoFactorState = { email: boolean; totp: boolean };

export async function getTwoFactor(): Promise<
  ({ ok: true } & TwoFactorState) | Extract<AuthResult, { ok: false }>
> {
  const result = await getAuthenticated('/api/auth/2fa');
  if (!result.ok) return result;
  const body = result.data;
  const isOn = (key: string) =>
    !!body &&
    typeof body === 'object' &&
    (body as Record<string, unknown>)[key] === true;
  return { ok: true, email: isOn('email_enabled'), totp: isOn('totp_enabled') };
}

// Secret TOTP en attente de confirmation. url (otpauth://…) devient le QR
// code ; secret sert à la saisie manuelle dans l'application.
export type TotpSecret = { secret: string; url: string };

// Activation TOTP, étape 1 : POST /api/auth/2fa/totp/setup { password } ->
// 200 { secret, url }. Le backend vérifie le mot de passe (400 "invalid
// password") puis enregistre un nouveau secret, encore inactif.
export async function setupTotp(
  password: string,
): Promise<({ ok: true } & TotpSecret) | Extract<AuthResult, { ok: false }>> {
  let res: Response;
  try {
    res = await fetch('/api/auth/2fa/totp/setup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'include',
      body: JSON.stringify({ password }),
    });
  } catch {
    return UPLINK_LOST;
  }
  if (!res.ok) {
    const message = await readMessage(res);
    // Même message que la 2FA email, pas « mot de passe actuel ».
    if (message === 'invalid password') return WRONG_PASSWORD;
    await refreshSession();
    return toError(res.status, message);
  }
  let body: unknown;
  try {
    body = await res.json();
  } catch {
    body = undefined;
  }
  if (
    body &&
    typeof body === 'object' &&
    'secret' in body &&
    typeof body.secret === 'string' &&
    'url' in body &&
    typeof body.url === 'string'
  ) {
    return { ok: true, secret: body.secret, url: body.url };
  }
  return {
    ok: false,
    title: 'Uplink lost',
    message: 'Réponse inattendue du serveur, réessaie.',
  };
}

const NO_TOTP_SETUP: Extract<AuthResult, { ok: false }> = {
  ok: false,
  title: 'Setup expired',
  message: "Aucun QR code en attente : relance l'activation.",
};

// Activation TOTP, étape 2 : POST /api/auth/2fa/totp/confirm { code } -> 200,
// la connexion demandera désormais le code. Code faux : 400 "invalid email or
// password" ; 404 "user not found" si aucun secret n'attend de confirmation.
export async function confirmTotp(code: string): Promise<AuthResult> {
  const reply = await call('POST', '/api/auth/2fa/totp/confirm', { code });
  if (reply?.message === 'invalid email or password') return WRONG_TOTP_CODE;
  if (reply?.message === 'user not found') return NO_TOTP_SETUP;
  const result = toResult(reply);
  if (!result.ok) await refreshSession();
  return result;
}

// DELETE /api/auth/2fa/totp -> 200 : le secret est effacé et la connexion ne
// demande plus le code de l'application.
export async function disableTotp(): Promise<AuthResult> {
  const result = await requestAuthenticated('DELETE', '/api/auth/2fa/totp');
  return result.ok ? { ok: true } : result;
}

// PATCH /api/auth/2fa/email { password, enabled } -> 200, 400 "email not
// validated", 400 "invalid email or password" si le mot de passe est faux.
// Ici seul le mot de passe est saisi : on ne parle pas d'email à l'utilisateur.
export async function setEmailTwoFactor(
  enabled: boolean,
  password: string,
): Promise<AuthResult> {
  const reply = await call('PATCH', '/api/auth/2fa/email', {
    password,
    enabled,
  });
  if (
    reply?.message === 'invalid email or password' ||
    reply?.message === 'invalid password'
  ) {
    return WRONG_PASSWORD;
  }
  const result = toResult(reply);
  if (result.ok) await getMe();
  else await refreshSession();
  return result;
}

// 4. Signup : enchaîne login puis synchronise la session
export async function signup(payload: SignupPayload): Promise<LoginResult> {
  const created = await post('/api/auth/signup', payload);
  if (!created.ok) return created;
  return login({ email: payload.email, password: payload.password });
}

// 5. Logout
export async function logout(): Promise<void> {
  try {
    await fetch('/api/auth/logout', {
      method: 'POST',
      credentials: 'include',
    });
  } finally {
    setCurrentUser(null);
  }
}

// 6. Profil : PATCH /api/auth/me { username?, email? } -> 204, 400 validation,
// 409 "username already used" / "email already used".
// Resynchronise currentUser dès la réussite.
export async function updateProfile(
  payload: ProfilePayload,
): Promise<AuthResult> {
  const result = await sendAuthenticated('PATCH', '/api/auth/me', payload);
  if (result.ok) await getMe();
  return result;
}

// Changement d'email : PATCH /api/auth/me { email } garde l'adresse actuelle
// et envoie un code à 6 chiffres, valable 10 minutes, à la nouvelle.
// pending vaut false si le serveur a remplacé l'adresse tout de suite
// (backend lancé hors conteneur, sans envoi de mails).
export type EmailChangeRequest =
  | { ok: true; pending: boolean }
  | Extract<AuthResult, { ok: false }>;

export async function requestEmailChange(
  email: string,
): Promise<EmailChangeRequest> {
  const result = await sendAuthenticated('PATCH', '/api/auth/me', { email });
  if (!result.ok) return result;
  const user = await getMe();
  return { ok: true, pending: user?.email !== email };
}

// POST /api/auth/verify-email/confirm-new-email { code } -> 200 : la nouvelle
// adresse remplace l'ancienne et compte comme vérifiée. 400 "invalid code",
// "timeout", "user does not exist" (aucun changement en attente), 409 si
// l'adresse a été prise entre-temps.
export async function confirmEmailChange(code: string): Promise<AuthResult> {
  const result = await sendAuthenticated(
    'POST',
    '/api/auth/verify-email/confirm-new-email',
    { code },
  );
  if (result.ok) await getMe();
  return result;
}

// 7. Mot de passe (connecté) : POST /api/auth/change-password
// { oldpassword, newpassword } -> 200, 400 "invalid password" si l'ancien
// est faux, 400 validation (password_complexity).
export async function changePassword(
  payload: PasswordPayload,
): Promise<AuthResult> {
  return sendAuthenticated('POST', '/api/auth/change-password', {
    oldpassword: payload.currentPassword,
    newpassword: payload.newPassword,
  });
}

// 8. Vérification d'email, en deux temps et connecté. Le code fait 6 chiffres,
// vaut 10 minutes, et une nouvelle demande remplace l'ancien code.
// POST /api/auth/verify-email/request -> 200, 400 "email already verified".
// Sans envoi de mails côté serveur, la demande vérifie l'email directement :
// on relit le profil pour le savoir.
export type VerificationRequest =
  | { ok: true; verified: boolean }
  | Extract<AuthResult, { ok: false }>;

export async function requestEmailVerification(): Promise<VerificationRequest> {
  const result = await sendAuthenticated(
    'POST',
    '/api/auth/verify-email/request',
    {},
  );
  if (!result.ok) return result;
  const user = await getMe();
  return { ok: true, verified: user?.verified === true };
}

// POST /api/auth/verify-email/confirm { code } -> 200, 400 "invalid code" ou
// "timeout". Resynchronise currentUser dès la réussite.
export async function confirmEmailVerification(
  code: string,
): Promise<AuthResult> {
  const result = await sendAuthenticated(
    'POST',
    '/api/auth/verify-email/confirm',
    { code },
  );
  if (result.ok) await getMe();
  return result;
}

// 9. Mot de passe oublié (déconnecté) : POST /api/auth/forgot-password
// { email } -> 200 lien envoyé (valable 15 minutes), 404 "user not found",
// 400 "email not verified", 500 "mails are disabled". Compte inconnu ou non
// vérifié : même réponse qu'un envoi, pour ne pas révéler quels emails ont un
// compte. Un 404 sans ce message reste une route absente (Module offline).
const UNDISCLOSED = new Set(['user not found', 'email not verified']);

export async function requestPasswordReset(email: string): Promise<AuthResult> {
  const reply = await call('POST', '/api/auth/forgot-password', { email });
  if (reply && (reply.ok || UNDISCLOSED.has(reply.message))) {
    return { ok: true };
  }
  return toResult(reply);
}

// 10. Nouveau mot de passe depuis le lien du mail : POST
// /api/auth/reset-password { password, token } -> 200, 400 validation
// (password_complexity). Le jeton sert une seule fois. Jeton invalide ou
// expiré : le backend répond pour l'instant 500 sans message utile, qu'on
// présente comme un lien expiré.
export async function resetPassword(
  payload: ResetPayload,
): Promise<AuthResult> {
  const reply = await call('POST', '/api/auth/reset-password', payload);
  if (reply?.status === 500) {
    return toError(reply.status, 'invalid or expired token');
  }
  return toResult(reply);
}

// 11. RGPD : export des données du compte.
export type AccountExport =
  | { ok: true; data: unknown }
  | Extract<AuthResult, { ok: false }>;

export function exportAccount(): Promise<AccountExport> {
  return getAuthenticated('/api/auth/me/export');
}

// 12. RGPD : suppression du compte.
export async function deleteAccount(password: string): Promise<AuthResult> {
  const result = await sendAuthenticated('DELETE', '/api/auth/me', {
    password,
  });
  if (result.ok) setCurrentUser(null);
  return result;
}
