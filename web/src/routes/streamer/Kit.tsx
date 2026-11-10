import { useDeleteStreamerKit, useSaveStreamerKit, useStreamerKit } from "../../api/streamer";
import { KitAddress } from "../../features/KitAddress";
import { de } from "../../i18n/de";
import { useStreamerContext } from "./context";

// Kit is /streamer/versand: where the streamer kit goes.
export default function Kit() {
  const { sel } = useStreamerContext();
  return <KitAddress query={useStreamerKit(sel)} save={useSaveStreamerKit(sel)} remove={useDeleteStreamerKit(sel)} t={de.streamer.kit} />;
}
