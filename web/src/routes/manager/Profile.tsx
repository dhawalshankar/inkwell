import { ImageUp } from "lucide-react";
import { useEffect, useState } from "react";
import { fieldError, formError } from "../../api/client";
import { useDeleteTeamLogo, useManagerTeam, useSaveProfile, useUploadTeamLogo, type ManagerTeam, type TeamProfile } from "../../api/manager";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImageField, useImagePick } from "../../features/admin/ImageField";
import { onSubmit } from "../../features/AuthCard";
import { TeamCrest } from "../../features/TeamCrest";
import { de } from "../../i18n/de";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, Dialog, Field, FormError, Query, Skeleton, useToast } from "../../ui";
import { useManagerContext } from "./context";

const t = de.manager.profile;

// Profile is /manager/profil: the team's public details and its logo.
export default function Profile() {
  const { slug } = useManagerContext();
  const query = useManagerTeam(slug);
  return (
    <Query query={query} loading={<Skeleton className="h-64" />}>
      {(data) => (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-2 xl:items-start">
          <ProfileForm key={slug} data={data} />
          <LogoCard key={`${slug}-logo`} data={data} />
        </div>
      )}
    </Query>
  );
}

// The router here can't block navigation, so only leaving the site asks first;
// within the app the badge shows what isn't saved.
function useLeaveWarning(dirty: boolean) {
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);
}

const fields = ["discord", "founded"];

function ProfileForm({ data }: { data: ManagerTeam }) {
  const save = useSaveProfile(data.team.slug);
  const toast = useToast();
  const saved: TeamProfile = { discord: data.team.discord, founded: data.team.founded };
  const [form, setForm] = useState(saved);
  const dirty = form.discord !== saved.discord || form.founded !== saved.founded;
  useLeaveWarning(dirty);
  const submit = () =>
    save.mutate(
      { discord: form.discord.trim(), founded: form.founded.trim() },
      {
        onSuccess: (body) => {
          setForm({ discord: body.team.discord, founded: body.team.founded });
          toast({ title: t.saved, tone: "success" });
        },
      },
    );
  return (
    <Card>
      <CardHeader>
        <CardTitle>{data.team.name}</CardTitle>
      </CardHeader>
      <CardBody>
        <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
          <p className="text-sm text-muted">{t.intro}</p>
          <Field
            label={t.discordLabel}
            maxLength={200}
            placeholder="https://"
            inputMode="url"
            value={form.discord}
            error={fieldError(save.error, "discord")}
            onChange={(e) => setForm((f) => ({ ...f, discord: e.target.value }))}
            hint={t.discordHint}
          />
          <Field
            label={t.foundedLabel}
            maxLength={20}
            value={form.founded}
            error={fieldError(save.error, "founded")}
            onChange={(e) => setForm((f) => ({ ...f, founded: e.target.value }))}
            hint={t.foundedHint}
          />
          <FormError>{formError(save.error, fields)}</FormError>
          <div className="flex flex-wrap items-center justify-end gap-3">
            {dirty && <Badge tone="warning">{t.unsaved}</Badge>}
            <Button type="submit" disabled={save.isPending} aria-busy={save.isPending || undefined}>
              {de.admin.save}
            </Button>
          </div>
        </form>
      </CardBody>
    </Card>
  );
}

function LogoCard({ data }: { data: ManagerTeam }) {
  const { slug, name, logoUrl } = data.team;
  const upload = useUploadTeamLogo(slug);
  const remove = useDeleteTeamLogo(slug);
  const toast = useToast();
  const image = useImagePick();
  const [pickKey, setPickKey] = useState(0);
  const [confirming, setConfirming] = useState(false);
  useLeaveWarning(image.file !== null);
  const uploadFile = () =>
    image.file &&
    upload.mutate(image.file, {
      onSuccess: () => {
        image.clear();
        setPickKey((k) => k + 1);
        toast({ title: t.logoSaved, tone: "success" });
      },
    });
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.logoTitle}</CardTitle>
      </CardHeader>
      <CardBody>
        <form className="flex flex-col gap-4" onSubmit={onSubmit(uploadFile)}>
          <p className="text-sm text-muted">{t.logoIntro}</p>
          <div className="flex items-center gap-4">
            {image.preview ? (
              <img src={image.preview} alt={t.logoPreview} className="size-20 rounded-lg border border-border object-contain" />
            ) : (
              <TeamCrest slug={slug} name={name} className="size-20" />
            )}
            {!logoUrl && !image.preview && <p className="text-sm text-muted">{t.logoNone}</p>}
          </div>
          <ImageField key={pickKey} label={t.logoFile} error={image.error} onPick={image.pick} />
          <FormError>{upload.error?.message}</FormError>
          <div className="flex flex-wrap justify-end gap-2">
            {logoUrl && (
              <Button variant="danger" className="sm:mr-auto" disabled={upload.isPending} onClick={() => setConfirming(true)}>
                {t.logoRemove}
              </Button>
            )}
            <Button type="submit" disabled={!image.file || upload.isPending}>
              <ImageUp />
              {t.logoUpload}
            </Button>
          </div>
        </form>
      </CardBody>
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog
            title={t.logoRemoveConfirm}
            description={t.logoRemoveHint}
            action={t.logoRemove}
            pending={remove.isPending}
            error={remove.error?.message}
            onConfirm={() =>
              remove.mutate(undefined, {
                onSuccess: () => {
                  setConfirming(false);
                  toast({ title: t.logoRemoved, tone: "success" });
                },
              })
            }
          />
        )}
      </Dialog>
    </Card>
  );
}
