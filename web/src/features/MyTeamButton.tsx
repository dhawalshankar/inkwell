import { Star } from "lucide-react";
import { de } from "../i18n/de";
import { useMyTeam } from "../lib/myTeam";
import { Button, useToast } from "../ui";

export function MyTeamButton({ slug, name }: { slug: string; name: string }) {
  const [myTeam, setMyTeam] = useMyTeam();
  const toast = useToast();
  const mine = myTeam === slug;
  return (
    <Button
      variant="secondary"
      aria-pressed={mine}
      title={mine ? de.myTeam.unfollowHint : undefined}
      onClick={() => {
        setMyTeam(mine ? null : slug);
        if (!mine) toast({ title: de.myTeam.followed(name) });
      }}
    >
      <Star aria-hidden fill={mine ? "currentColor" : "none"} className={mine ? "text-accent" : undefined} />
      {mine ? de.myTeam.following : de.myTeam.follow}
    </Button>
  );
}
