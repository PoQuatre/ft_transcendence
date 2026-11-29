import { LegalDocument } from '~/components/legal-document/LegalDocument';

const highlights = [
  {
    title: 'Play fair',
    text: 'No cheating, bots or exploits. Win in the arena.',
  },
  {
    title: 'Stay safe',
    text: 'Keep your password and API key private. You answer for your account.',
  },
  {
    title: 'Be decent',
    text: 'Respect other pilots in usernames and chat.',
  },
];

const sections = [
  {
    id: 'acceptance',
    title: 'Acceptance of terms',
    paragraphs: [
      'By creating an account or playing ft_transcendence, you agree to these terms. If you do not agree, please do not use the service.',
      'These terms apply to every visitor, guest and registered pilot.',
    ],
  },
  {
    id: 'account',
    title: 'Your account',
    paragraphs: [
      'You must give a valid email address when you sign up and verify it to use friends and chat. Keep your password secure.',
      'You are responsible for everything done with your account and your API key. If you think someone else has access, change your password and revoke your key from the settings.',
      'You can play as a guest without an account. Guest results are not linked to any account and appear as [ANONYM].',
    ],
  },
  {
    id: 'fairPlay',
    title: 'Fair play',
    paragraphs: [
      "Do not use cheats, bots, scripts or exploits, and do not interfere with matches or with other pilots' connections.",
      'Report bugs you find instead of abusing them.',
    ],
  },
  {
    id: 'api',
    title: 'Public API',
    paragraphs: [
      'Your API key is personal: do not share it or put it in public code. Requests are rate limited, and abusive use may lead to the key being revoked.',
    ],
  },
  {
    id: 'conduct',
    title: 'Content and conduct',
    paragraphs: [
      'Usernames and chat messages must not be hateful, harassing, unlawful or misleading.',
      'We may remove content or rename accounts that break these rules.',
    ],
  },
  {
    id: 'service',
    title: 'Availability',
    paragraphs: [
      'ft_transcendence is a student project made at 42. It is provided as is, without any guarantee of availability, and may change or stop at any time.',
    ],
  },
  {
    id: 'contact',
    title: 'Changes and contact',
    paragraphs: [
      'We may update these terms and will show the new date above. Continued use means you accept the update.',
      'For questions, contact the team through the project repository.',
    ],
  },
];

export default function Terms() {
  return (
    <LegalDocument
      title="Terms of service"
      titlePrefix="Terms of "
      accentTitle="Service"
      highlights={highlights}
      sections={sections}
    />
  );
}
