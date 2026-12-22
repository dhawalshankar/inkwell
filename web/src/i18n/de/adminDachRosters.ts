import type { DachProvisional } from "../../api/adminDachRosters";
import type { DachIssue } from "../../api/managerDachRoster";

const slotLabel = (slot: number, last: number) => (slot === 0 ? "ab Saisonstart" : slot > last ? "ab der Finalrunde" : `ab Spieltag ${slot}`);

export const adminDachRosters = {
  dachRosters: {
    section: "Kader & Wechsel",
    intro:
      "Die Ligaleitung trägt in Saisons nach dem Ligakonzept 2027 jeden Wechsel ein, entscheidet offene Spielberechtigungen und prüft Teams, deren Kader unter sechs Personen gefallen ist.",
    noSeason: "Keine Saison spielt nach dem Ligakonzept 2027.",
    provisionalTitle: "Vorläufig – Entscheidung des Ligarats steht aus",
    provisionalIntro:
      "Diese Seite setzt Vorschläge um, die der Ligarat noch nicht beschlossen hat (Stand 19. Dezember 2026, docs/season-4.md). Sie gelten nur vorläufig für Umsetzung und Probeläufe.",
    provisional: {
      transfer_authority:
        "Wechsel: Die Ligaleitung trägt jeden Wechsel ein, auch wenn das abgebende Team die Person schon ausgetragen hat. Teams können einen Wechsel nicht selbst durch erneute Meldung abschließen. Das Ligakonzept (§9) nennt keine zuständige Stelle.",
      departure_below_six:
        "Weniger als sechs: Abgänge bleiben erlaubt; das Team wird zur Prüfung markiert. Ein kurzer Kader allein sperrt keine Begegnung, vier spielberechtigte Personen und die Tischaufsicht bleiben nötig. Das Ligakonzept (§9) regelt die Folge nicht.",
    } satisfies Record<DachProvisional, string>,
    pendingBadge: "Ligarat offen",

    reviewTitle: "Zur Prüfung",
    reviewIntro: (min: number) =>
      `Teams, deren Kader seit Saisonbeginn unter ${min} Personen gefallen ist. Die Markierung sperrt keine Begegnung; sie dient nur der Prüfung durch die Ligaleitung.`,
    reviewNone: "Kein Team ist zur Prüfung markiert.",
    teamsTitle: "Alle Kader",
    teamCol: "Team",
    divisionCol: "Liga",
    sizeCol: "Kader",
    eligibleCol: "Spielberechtigt",
    additionsCol: "Nachnominierungen",
    stateCol: "Stand",
    division: (n: number) => (n ? `Liga ${n}` : "Relegation"),
    size: (n: number, max: number) => `${n}/${max}`,
    eligible: (n: number, slot: number, last: number) => (slot === 0 ? `${n} zum Saisonstart` : slot > last ? `${n} in der Finalrunde` : `${n} an Spieltag ${slot}`),
    tooFewEligible: (min: number) => `Weniger als ${min} spielberechtigt`,
    additions: (used: number, max: number) => `${used}/${max}`,
    lastDeparture: (at: string) => `Letzter Abgang ${at}`,
    ready: "Startklar",
    reviewBadge: "Prüfung",
    issues: {
      below_minimum: "Unter sechs (Anmeldung)",
      below_minimum_review: "Unter sechs seit Saisonbeginn",
      above_maximum: "Über zwölf",
      no_manager: "Kein Teammanager",
      several_managers: "Mehrere Teammanager",
      no_country: "Land fehlt",
    } satisfies Record<DachIssue, string>,

    transferTitle: "Wechsel eintragen",
    transferIntro:
      "Während der Saison wechselt eine Person nur in ein Team der anderen Liga (§9). Der Wechsel zählt als Nachnominierung des aufnehmenden Teams. Steht die Person noch im Kader ihres Teams, endet diese Meldung mit dem Wechsel; frühere Aufstellungen bleiben erhalten.",
    searchLabel: "Person",
    searchPlaceholder: "Name oder Spitzname",
    searchTooShort: "Mindestens zwei Buchstaben eingeben.",
    searchNoMatch: "Niemand gefunden. Gesucht wird unter Personen, die in dieser Saison in einem Kader stehen oder standen.",
    candidateHint: (team: string, active: boolean) => (active ? `bei ${team}` : `ausgetragen bei ${team}`),
    chosen: (name: string) => `Gewählt: ${name}`,
    from: (team: string, division: number, active: boolean) =>
      active ? `Steht im Kader von ${team} (${division ? `Liga ${division}` : "Relegation"}).` : `Von ${team} (${division ? `Liga ${division}` : "Relegation"}) bereits ausgetragen.`,
    toLabel: "Aufnehmendes Team",
    toPlaceholder: "Team wählen",
    toOption: (name: string, division: number, left: number) => `${name} · Liga ${division} · noch ${left} Nachnominierungen`,
    noTarget: "Kein Team der anderen Liga kann die Person aufnehmen.",
    dropsBelow: (team: string, min: number) =>
      `${team} fällt damit unter ${min} Personen und wird zur Prüfung markiert. Spielen darf das Team weiter (vorläufige Regel).`,
    departingLabel: "Wer geht dafür?",
    departingPlaceholder: "Person wählen",
    departingHint: (max: number) => `Der Kader des aufnehmenden Teams ist voll (höchstens ${max}): Eine Person muss im selben Zug gehen (§9).`,
    attest: (name: string) => `Ich bestätige, dass ${name} mindestens 13 Jahre alt ist (Ligakonzept §2) und dass bei unter 16-Jährigen die Eltern der Teilnahme zugestimmt haben.`,
    submitTransfer: "Wechsel eintragen",
    transferred: (name: string, team: string) => `${name} wechselt zu ${team}`,

    pendingTitle: "Offene Spielberechtigungen",
    pendingIntro:
      "Bei einer Meldung zwischen zwei Spieltagen gilt vorläufig der nächste Spieltag. Die Zustimmung des Ligarats steht noch aus. Ist kein nächster Spieltag bekannt, legt die Ligaleitung die Spielberechtigung mit Begründung fest.",
    pendingNone: "Keine Entscheidung offen.",
    pendingRow: (name: string, team: string, kind: string, at: string) => `${name} · ${team} · ${kind} am ${at}`,
    slotLabel: "Spielberechtigt",
    slotPlaceholder: "Spieltag wählen",
    slot: slotLabel,
    rulingLabel: "Begründung",
    rulingHint: "Erscheint im Kader und im Prüfprotokoll.",
    submitRuling: "Entscheiden",
    ruled: (name: string) => `Spielberechtigung für ${name} festgelegt`,

    attestationTitle: "Altersbestätigungen",
    attestationIntro:
      "War eine Bestätigung des Mindestalters falsch, zieh sie hier zurück. Bis zu einer neuen kann die Person nicht aufgestellt werden und kein Deck abgeben. Steht sie schon in einer Aufstellung, muss vor dem Würfeln jemand anderes hinein; weniger als 60 Minuten vor Beginn trägt das die Ligaleitung ein. Veröffentlichte Ergebnisse bleiben.",
    attestationMissing: "Ohne Altersbestätigung",
    attestationSearch: "Person für die Altersbestätigung",
    attestationRenew: "Bestätigen",
    attestationRenewFor: (name: string) => `Alter von ${name} bestätigen`,
    attestationState: (name: string, team: string, attested: boolean) => `${name} · ${team} · ${attested ? "Mindestalter bestätigt" : "ohne Altersbestätigung"}`,
    attestationReason: "Grund",
    attestationReasonHint: "Erscheint im Prüfprotokoll.",
    attestationWithdraw: "Bestätigung zurückziehen",
    attestationWithdrawn: (name: string) => `Altersbestätigung für ${name} zurückgezogen`,
    attestationGive: "Neu bestätigen",
    attestationGiven: (name: string) => `Mindestalter von ${name} bestätigt`,

    historyTitle: "Nachnominierungen und Wechsel",
    historyIntro:
      "Falsch eingetragen? Berichtige den ersten Spieltag oder nimm die Meldung ganz zurück. Beides braucht einen Grund und steht danach im Prüfprotokoll; die Meldung selbst bleibt in der Liste.",
    historyNone: "Noch keine Nachnominierung und kein Wechsel.",
    history: (player: string, from: string | null, to: string) => (from ? `${player}: ${from} → ${to}` : `${player}: neu bei ${to}`),
    historyMeta: (at: string, by: string | null) => (by ? `${at} · eingetragen von ${by}` : at),
    effective: (slot: number | null, last: number) => (slot === null ? "Spielberechtigung offen" : slotLabel(slot, last)),
    ruling: (text: string) => `Entscheidung: ${text}`,
    voidedBadge: "Zurückgenommen",
    voided: (at: string, reason: string) => `Zurückgenommen am ${at}: ${reason}`,
    changeStart: "Beginn ändern",
    changeStartOf: (name: string) => `Beginn von ${name} ändern`,
    startTitle: (name: string) => `Beginn ändern: ${name}`,
    startIntro: (joined: string, earliest: string) =>
      `Gemeldet am ${joined}. Nach diesem Tag ist frühestens „${earliest}“ möglich (§9). Verlegte Spiele früherer Spieltage zählen nicht dazu.`,
    startSaved: (name: string) => `Beginn für ${name} geändert`,
    void: "Zurücknehmen",
    voidOf: (name: string) => `Meldung von ${name} zurücknehmen`,
    voidTitle: (name: string) => `Meldung zurücknehmen: ${name}`,
    voidIntro: (team: string) => `Die Person verlässt den Kader von ${team}, und das Team bekommt die Nachnominierung zurück.`,
    voidRestores:
      "Wer im selben Zug gegangen ist, kommt zurück, wenn im Kader noch Platz ist und die Person in keinem anderen steht. Bei einem Wechsel gilt das auch für die Person selbst und ihr altes Team.",
    voidSaved: (name: string) => `Meldung von ${name} zurückgenommen`,
    reasonLabel: "Grund",
    reasonHint: "Erscheint hier und im Prüfprotokoll.",
    leftAgain: (at: string) => `seit ${at} nicht mehr im Kader`,
    kinds: { initial: "Erstkader", addition: "Nachnominierung", transfer: "Wechsel" },
  },
};
