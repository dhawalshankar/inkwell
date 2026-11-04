const dateTime = new Intl.DateTimeFormat("de-DE", {
  weekday: "short",
  day: "2-digit",
  month: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  timeZone: "Europe/Berlin",
});

export function formatMatchDate(value: string | number) {
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? null : dateTime.format(d);
}
