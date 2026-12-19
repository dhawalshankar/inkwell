import type { DachStaffRole } from "../../api/managerDachStaff";

export const managerDachStaff = {
  title: "Beobachter außerhalb des Kaders",
  intro:
    "Kaderspieler, Manager und Stellvertretungen dürfen ohnehin an den Tischen beobachten. Hier benennt ihr weitere Personen mit eigenem Konto, die für euer Team beobachten sollen. Eine Benennung gibt nur das Beobachten frei; Rechte für das Team vergebt ihr oben unter Stellvertretungen.",
  provisional:
    "Vorläufige Regelung, vom Ligarat noch nicht beschlossen: Beobachten berechtigt weder zum Spielen noch zur Aufstellung oder Ergebnisbestätigung. Wer für ein anderes Team dieser Saison tätig ist, kann nicht benannt werden.",
  empty: "Noch niemand benannt.",
  readOnly: "Benennen können nur die Manager des Teams und die Ligaleitung.",
  add: "Person benennen",
  nameCol: "Anzeigename",
  roleCol: "Rolle",
  sinceCol: "Seit",
  roles: { staff: "Staff", deputy: "Stellvertretung (nur Beobachten)" } satisfies Record<DachStaffRole, string>,
  actionsFor: (name: string) => `Aktionen für ${name}`,
  revoke: "Benennung aufheben",
  revokeConfirm: (name: string) => `Benennung von ${name} aufheben?`,
  revokeHint: "Die Person kann danach nicht mehr für euer Team beobachten. Bereits eingetragene Beobachtungen bleiben erhalten.",
  revoked: (name: string) => `${name} ist nicht mehr benannt`,
  dialogTitle: "Person benennen",
  dialogIntro: "Die Person braucht ein aktives Konto. Ihre E-Mail-Adresse dient nur zum Finden des Kontos und wird nirgends angezeigt.",
  emailLabel: "E-Mail-Adresse des Kontos",
  displayNameLabel: "Anzeigename",
  displayNameHint: "So erscheint die Person im Spielraum und in Übersichten.",
  roleLabel: "Rolle",
  submit: "Benennen",
  designated: (name: string) => `${name} ist benannt`,
};
