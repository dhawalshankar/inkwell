import { de } from "../i18n/de";

// Placeholder until the caster slice's briefing lands; it replaces this file.
export function CasterBriefing({ matchId }: { matchId: number }) {
  return (
    <h2 className="text-xl" data-match={matchId}>
      {de.streamer.sections.briefing}
    </h2>
  );
}
