export const adminPlayerAccount = {
  menu: "Eigenes Konto …",
  title: (name: string) => `Eigenes Konto von ${name}`,
  intro:
    "Nur ein von der Ligaleitung bestätigtes eigenes Konto kann für die Person als Stellvertretung im Team handeln. Eine Person hat höchstens ein Konto, ein Konto gehört höchstens einer Person.",
  none: "Noch kein Konto bestätigt.",
  disabled: "gesperrt",
  verifiedOn: (when: string, by: string | null) => (by ? `Bestätigt am ${when} von ${by}` : `Bestätigt am ${when}`),
  reasonShown: "Grund",
  emailLabel: "E-Mail-Adresse des Kontos",
  reasonLabel: "Wie wurde das bestätigt?",
  reasonHint: "Zum Beispiel „persönlich auf dem Turnier“ oder „über Discord bestätigt“. Steht im Protokoll.",
  verify: "Konto bestätigen",
  verified: (name: string) => `Konto von ${name} bestätigt`,
  revoke: "Verknüpfung lösen",
  revokeLabel: "Warum wird die Verknüpfung gelöst?",
  revokeHint: "Damit enden auch die Stellvertretungen, die auf diesem Konto beruhen. Der Grund steht im Protokoll.",
  revoked: (name: string) => `Verknüpfung für ${name} gelöst`,
};
