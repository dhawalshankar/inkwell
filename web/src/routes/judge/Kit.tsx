import { useDeleteKit, useJudgeKit, useSaveKit } from "../../api/judge";
import { KitAddress } from "../../features/KitAddress";
import { de } from "../../i18n/de";

// Kit is /judge/versand: where the judge kit goes.
export default function Kit() {
  return <KitAddress query={useJudgeKit()} save={useSaveKit()} remove={useDeleteKit()} t={de.judge.kit} />;
}
