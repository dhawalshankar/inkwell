import { ImageUp } from "lucide-react";
import { useState } from "react";
import { de } from "../i18n/de";
import { Button, Dialog, DialogCancel, DialogContent, FormError, useToast } from "../ui";
import { ConfirmDialog } from "./admin/ConfirmDialog";
import { ImageField, useImagePick } from "./admin/ImageField";
import { onSubmit } from "./AuthCard";
import { PhotoConsent } from "./PhotoConsent";
import { PlayerAvatar } from "./PlayerAvatar";

const t = de.manager.roster;

type Change<V> = { mutate: (vars: V, options: { onSuccess: () => void }) => void; isPending: boolean; error: Error | null };

// PlayerPhotoDialog is where a team's manager keeps a player's photo and the
// player's consent to it. It stays open after an upload.
export function PlayerPhotoDialog({
  player,
  upload,
  remove,
  consent,
}: {
  player: { id: number; slug: string; name: string; photoUrl: string | null; photoConsent: boolean };
  upload: Change<{ id: number; file: File }>;
  remove: Change<number>;
  consent: Change<{ id: number; consent: boolean }>;
}) {
  const toast = useToast();
  const image = useImagePick();
  // A new input after each upload, so it doesn't still show the uploaded file.
  const [picker, setPicker] = useState(0);
  const [confirming, setConfirming] = useState(false);
  const pending = upload.isPending || remove.isPending;

  return (
    <DialogContent title={t.photoTitle(player.name)} description={t.photoIntro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto" dirty={image.file !== null}>
      <form
        className="flex flex-col gap-4"
        onSubmit={onSubmit(
          () =>
            image.file &&
            upload.mutate(
              { id: player.id, file: image.file },
              {
                onSuccess: () => {
                  image.clear();
                  setPicker((n) => n + 1);
                  toast({ title: t.photoSaved, tone: "success" });
                },
              },
            ),
        )}
      >
        <div className="flex items-center gap-4">
          {image.preview ? (
            <img src={image.preview} alt={t.photoPreview} className="size-24 rounded-lg border border-border object-cover" />
          ) : player.photoUrl ? (
            <img src={player.photoUrl} alt={t.photoAlt(player.name)} className="size-24 rounded-lg border border-border object-cover" />
          ) : (
            <PlayerAvatar slug={player.slug} name={player.name} className="size-24 text-xl" />
          )}
          {!player.photoUrl && !image.preview && <p className="text-sm text-muted">{t.photoNone}</p>}
        </div>
        <ImageField key={picker} label={t.photoFile} error={image.error} onPick={image.pick} />
        <FormError>{upload.error?.message}</FormError>
        <div className="flex flex-wrap justify-end gap-2">
          {player.photoUrl && (
            <Button variant="danger" className="sm:mr-auto" disabled={pending} onClick={() => setConfirming(true)}>
              {t.photoRemove}
            </Button>
          )}
          <DialogCancel>{de.admin.done}</DialogCancel>
          <Button type="submit" disabled={!image.file || pending}>
            <ImageUp />
            {t.photoUpload}
          </Button>
        </div>
      </form>
      <PhotoConsent
        name={player.name}
        consent={player.photoConsent}
        pending={consent.isPending}
        error={consent.error?.message}
        onChange={(value, onSuccess) => consent.mutate({ id: player.id, consent: value }, { onSuccess })}
      />
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog
            title={t.photoRemoveConfirm(player.name)}
            description={t.photoRemoveHint}
            action={t.photoRemove}
            pending={remove.isPending}
            error={remove.error?.message}
            onConfirm={() =>
              remove.mutate(player.id, {
                onSuccess: () => {
                  setConfirming(false);
                  toast({ title: t.photoRemoved, tone: "success" });
                },
              })
            }
          />
        )}
      </Dialog>
    </DialogContent>
  );
}
