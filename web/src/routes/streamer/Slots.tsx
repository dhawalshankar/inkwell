import { useCreateStreamerSlot, useDeleteStreamerSlot, useStreamerSlots } from "../../api/streamer";
import { AvailabilitySlots } from "../../features/AvailabilitySlots";
import { de } from "../../i18n/de";
import { useStreamerContext } from "./context";

// Slots is /streamer/verfuegbarkeit: the windows in which the streamer can stream a match.
export default function Slots() {
  const { sel } = useStreamerContext();
  return <AvailabilitySlots query={useStreamerSlots(sel)} create={useCreateStreamerSlot(sel)} remove={useDeleteStreamerSlot(sel)} t={de.streamer.slots} />;
}
