export const consent = {
  consent: {
    title: "Veröffentlichung",
    given: (day: string, by: string | null) => `Zugestimmt am ${day}${by ? ` von ${by}` : ""}.`,
    give: "Zustimmen",
    withdraw: "Zustimmung zurückziehen",
    withdrawConfirm: "Zustimmung zurückziehen?",
    withdrawAction: "Zurückziehen",
    saved: "Zustimmung gespeichert",
    withdrawn: "Zustimmung zurückgezogen",
  },
} as const;
