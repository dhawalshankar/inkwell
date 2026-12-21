import { useState } from "react";
import { useAdminSeasons } from "../../api/admin";
import { useSetRatingSeason, type AdminTournamentDetail } from "../../api/adminQuali";
import { fieldError, formError } from "../../api/client";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, Card, CardBody, DialogCancel, DialogContent, FormError, Select, useToast } from "../../ui";

const t = de.admin.qualiRating;
const common = de.admin;

// RatingCard shows the two seasons a qualifier is tied to: the one whose
// relegation it decides and the one whose ELO its individual Bo3s count
// toward, which an admin may change with a reason until play starts.
export function RatingCard({ data, onChange }: { data: AdminTournamentDetail; onChange: () => void }) {
  const x = data.tournament;
  const { locked, assignment } = data.rating;
  return (
    <Card>
      <CardBody className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-xl">{t.title}</h2>
          <Badge tone="warning">{t.provisionalBadge}</Badge>
        </div>
        <ul className="flex flex-col gap-1 text-sm">
          <li>{x.seasonName ? t.decides(x.seasonName) : t.decidesNone}</li>
          <li>{x.ratingSeasonName ? t.rated(x.ratingSeasonName) : t.ratedNone}</li>
          <li className="text-muted">{t.format(common.seasons.competitionNames[x.format])}</li>
        </ul>
        {assignment ? (
          <p className="text-sm">
            <span className="text-muted">{t.assigned(formatDateTime(assignment.at) ?? assignment.at, assignment.by)}: </span>„{assignment.reason}“
          </p>
        ) : (
          <p className="text-sm text-muted">{t.unassigned}</p>
        )}
        <p className="max-w-prose text-xs text-muted">{t.provisional}</p>
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="secondary" disabled={locked} onClick={onChange}>
            {t.change}
          </Button>
          <span className="text-sm text-muted">{locked ? t.locked : t.open}</span>
        </div>
      </CardBody>
    </Card>
  );
}

export function RatingDialog({ data, onDone }: { data: AdminTournamentDetail; onDone: () => void }) {
  const x = data.tournament;
  const save = useSetRatingSeason(x.id);
  const seasons = (useAdminSeasons().data?.seasons ?? []).filter((s) => s.competitionFormat === "dach2027" || s.id === x.ratingSeasonId);
  const toast = useToast();
  const initial = x.ratingSeasonId == null ? "none" : String(x.ratingSeasonId);
  const [season, setSeason] = useState(initial);
  const [reason, setReason] = useState("");
  const err = save.error;
  const submit = () =>
    save.mutate(
      { ratingSeasonId: season === "none" ? null : Number(season), reason },
      {
        onSuccess: () => {
          toast({ title: t.dialog.saved, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.dialog.title} description={t.dialog.intro} dirty={season !== initial || reason !== ""}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <p className="text-sm">{x.seasonName ? t.decides(x.seasonName) : t.decidesNone}</p>
        <Select
          label={t.dialog.ratingSeason}
          value={season}
          onValueChange={setSeason}
          className="w-full"
          options={[{ value: "none", label: t.dialog.none }, ...seasons.map((s) => ({ value: String(s.id), label: s.name }))]}
        />
        <p className="-mt-3 text-xs text-muted">{t.dialog.hint}</p>
        <TextArea
          label={t.dialog.reason}
          rows={3}
          required
          maxLength={500}
          value={reason}
          error={fieldError(err, "reason")}
          onChange={(e) => setReason(e.target.value)}
        />
        <p className="-mt-3 text-xs text-muted">{t.dialog.reasonHint}</p>
        <FormError>{formError(err, ["reason"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={save.isPending || season === initial}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}
