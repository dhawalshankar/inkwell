const askLeague = "Frag bei der Ligaleitung nach einem neuen Link.";

export const oldLink = {
  title: "Dieser Link gehört zur alten Ligaseite",
  body: "Er funktioniert hier nicht mehr.",
  // By the first part of the old address.
  kinds: {
    "passwort-reset": {
      hint: "Passwörter der alten Seite gelten hier nicht. Hast du hier schon ein Konto, lass dir einen neuen Link schicken. Sonst lädt dich die Ligaleitung ein.",
      action: "Passwort zurücksetzen",
      to: "/passwort-reset",
    },
    "account-signup": { hint: `Einladungen der alten Seite gelten hier nicht. ${askLeague}`, action: "Zur Anmeldung", to: "/login" },
    "manager-signup": { hint: `Einladungen der alten Seite gelten hier nicht. ${askLeague}`, action: "Zur Anmeldung", to: "/login" },
    roster: { hint: "In den Kader trägt dich hier der Manager deines Teams ein.", action: "Zu den Teams", to: "/teamuebersicht" },
    r: { hint: "Der Matchraum ist hier auf der Seite des Matches. Du findest es im Kalender.", action: "Zum Kalender", to: "/kalender" },
    caster: { hint: "Frag die Person, die das Match streamt, nach einem neuen Link.", action: "Zum Kalender", to: "/kalender" },
    "judge-test": { hint: askLeague, action: "Zur Startseite", to: "/" },
  } as Partial<Record<string, { hint: string; action: string; to: string }>>,
};
