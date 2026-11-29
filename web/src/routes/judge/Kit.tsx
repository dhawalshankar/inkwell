import { useDeleteKit, useJudgeKit, useJudgeMatches, useSaveKit } from "../../api/judge";
import { KitAddress } from "../../features/KitAddress";
import { de } from "../../i18n/de";
import { Panel } from "../manager/scheduleParts";

const t = de.judge.kit;

// Kit is /judge/versand: where the judge's kit and boosters go, and how many
// matches of the season count for the compensation.
export default function Kit() {
  const judged = useJudgeMatches().data?.judged;
  return (
    <div className="flex flex-col gap-6">
      {judged !== undefined && (
        <div className="max-w-2xl">
          <Panel title={t.compensationTitle}>
            <p className="text-sm">{t.compensation(judged)}</p>
          </Panel>
        </div>
      )}
      <KitAddress query={useJudgeKit()} save={useSaveKit()} remove={useDeleteKit()} t={t} />
    </div>
  );
}
