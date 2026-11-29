import { LegalDocument } from '~/components/legal-document/LegalDocument';

const highlights = [
  {
    title: 'Minimal data',
    text: 'We only keep what your account, your friends and your matches need.',
  },
  {
    title: 'No tracking',
    text: 'No ads, no analytics, no third parties. One session cookie, nothing else.',
  },
  {
    title: 'Your control',
    text: 'Export your data or delete your account at any time from the settings.',
  },
];

const sections = [
  {
    id: 'collect',
    title: 'Data we collect',
    paragraphs: [
      'Account: your email address, your username and your password. The password is hashed with bcrypt and never stored in clear.',
      'Activity: your friends list and friend requests, the chat messages you send, your game statistics (kills, destroyed shapes, XP) and your match history.',
      'Public API: if you create an API key, we store only a hash of it, its first characters and when it was last used.',
      'You can play without an account. Guests are not tracked: their results are not linked to anyone and they appear as [GUEST] in match results.',
    ],
  },
  {
    id: 'usage',
    title: 'How we use it',
    paragraphs: [
      'We use your data only to run ft_transcendence: signing you in, showing your friends and conversations, running matches, and building leaderboards and profiles.',
      'We send you emails only for your account: the verification code, password resets, and the confirmation of a data export or an account deletion.',
    ],
  },
  {
    id: 'cookies',
    title: 'Cookies',
    paragraphs: [
      'We use a single session cookie to keep you signed in. It is required for the service to work and is never used for tracking.',
      'You are signed out after 1 hour without activity and after 24 hours at most, or after 30 days without activity and 90 days at most if you check "stay signed in". Logging out ends the session immediately.',
    ],
  },
  {
    id: 'sharing',
    title: 'Sharing and visibility',
    paragraphs: [
      'Your username and game statistics are visible to other pilots, for example on the leaderboard and on your profile. In match history, only your friends see your username: other players see you as [ANONYM]. Your chat messages are only visible to the friend you send them to.',
      'Your email address and password are never shown to other users. We do not sell or share your data with third parties, unless the law requires it.',
    ],
  },
  {
    id: 'security',
    title: 'Storage and security',
    paragraphs: [
      'All connections use HTTPS. Requests go through a web application firewall, and server secrets are kept in a dedicated secret manager (HashiCorp Vault). Passwords, reset links and API keys are stored hashed.',
      "We keep your data while your account is active. When you delete your account, your profile, friends, messages, statistics and API key are erased immediately and you are signed out. In other players' match history, your past results stay, shown as [ANONYM].",
    ],
  },
  {
    id: 'rights',
    title: 'Your rights',
    paragraphs: [
      'Under the GDPR, you can access, correct, export and delete your data. From the settings you can change your username, email and password, download all your data as a JSON file, and delete your account after confirming your password. Both the export and the deletion are confirmed by email.',
      'For any other request, contact the team (see below).',
    ],
  },
  {
    id: 'contact',
    title: 'Changes and contact',
    paragraphs: [
      'We may update this policy and will show the new date above.',
      'ft_transcendence is a student project made at 42. For questions or requests, contact the team through the project repository.',
    ],
  },
];

export default function Privacy() {
  return (
    <LegalDocument
      title="Privacy"
      accentTitle="Privacy"
      highlights={highlights}
      sections={sections}
    />
  );
}
