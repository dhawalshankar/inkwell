import { useCreateJudgeSlot, useDeleteJudgeSlot, useJudgeSlots } from "../../api/judge";
import { AvailabilitySlots } from "../../features/AvailabilitySlots";
import { de } from "../../i18n/de";

// Slots is /judge/verfuegbarkeit: the windows in which the judge can take a match.
export default function Slots() {
  return <AvailabilitySlots query={useJudgeSlots()} create={useCreateJudgeSlot()} remove={useDeleteJudgeSlot()} t={de.judge.slots} />;
}
