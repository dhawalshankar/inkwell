import { ImageUp } from "lucide-react";
import { useId, useState } from "react";
import { fieldError } from "../../api/client";
import type { StreamerLinks } from "../../api/streamer";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImageField, useImagePick } from "../../features/admin/ImageField";
import { onSubmit } from "../../features/AuthCard";
import { PlayerAvatar } from "../../features/PlayerAvatar";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { Button, Dialog, Field, FormError, useToast } from "../../ui";

const t = de.streamer.profile;

export type ProfileForm = StreamerLinks & { name: string; bio: string; public: boolean };

export const linkKeys = ["twitch", "youtube", "instagram", "twitterX", "facebook", "streamUrl"] as const;

export const profileFields = ["name", "bio", ...linkKeys, "public"];

export const profileOf = (p: ProfileForm): ProfileForm => ({
  name: p.name,
  bio: p.bio,
  twitch: p.twitch,
  youtube: p.youtube,
  instagram: p.instagram,
  twitterX: p.twitterX,
  facebook: p.facebook,
  streamUrl: p.streamUrl,
  public: p.public,
});

export const trimmed = (p: ProfileForm): ProfileForm => {
  const out = { ...p, name: p.name.trim(), bio: p.bio.trim() };
  for (const k of linkKeys) out[k] = p[k].trim();
  return out;
};

export const sameProfile = (a: ProfileForm, b: ProfileForm) => (Object.keys(a) as (keyof ProfileForm)[]).every((k) => a[k] === b[k]);

// ProfileFields are a streamer profile's public fields, shared by the
// streamer's own form and the admin's edit dialog.
export function ProfileFields({ form, onChange, error }: { form: ProfileForm; onChange: (next: ProfileForm) => void; error: Error | null }) {
  const publicId = useId();
  const set = <K extends keyof ProfileForm>(key: K, value: ProfileForm[K]) => onChange({ ...form, [key]: value });
  return (
    <>
      <Field label={t.name} required maxLength={100} autoComplete="off" value={form.name} error={fieldError(error, "name")} onChange={(e) => set("name", e.target.value)} />
      <TextArea label={t.bio} rows={4} maxLength={1000} hint={t.bioHint} value={form.bio} error={fieldError(error, "bio")} onChange={(e) => set("bio", e.target.value)} />
      <fieldset className="flex flex-col gap-3">
        <legend className="mb-1 text-sm font-semibold">{t.linksTitle}</legend>
        <div className="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-2">
          {linkKeys.map((k) => (
            <Field
              key={k}
              label={t[k]}
              type="url"
              inputMode="url"
              placeholder="https://"
              maxLength={300}
              value={form[k]}
              error={fieldError(error, k)}
              onChange={(e) => set(k, e.target.value)}
            />
          ))}
        </div>
      </fieldset>
      <div className="flex items-start gap-3">
        <input id={publicId} type="checkbox" className="mt-0.5 size-5 shrink-0 accent-[var(--accent)]" checked={form.public} onChange={(e) => set("public", e.target.checked)} />
        <div className="flex flex-col">
          <label htmlFor={publicId} className="text-sm font-medium">
            {t.public}
          </label>
          <p className="text-xs text-muted">{t.publicHint}</p>
        </div>
      </div>
    </>
  );
}

type PhotoProps = {
  slug: string;
  name: string;
  photoUrl: string | null;
  upload: (file: File, onSuccess: () => void) => void;
  remove: (onSuccess: () => void) => void;
  uploading: boolean;
  removing: boolean;
  uploadError?: string;
  removeError?: string;
  onPending?: (pending: boolean) => void;
};

export function PhotoForm({ slug, name, photoUrl, upload, remove, uploading, removing, uploadError, removeError, onPending }: PhotoProps) {
  const toast = useToast();
  const image = useImagePick();
  const [pickKey, setPickKey] = useState(0);
  const [confirming, setConfirming] = useState(false);
  const pick = (file: File | null) => {
    image.pick(file);
    onPending?.(file !== null);
  };
  const submit = () =>
    image.file &&
    upload(image.file, () => {
      image.clear();
      onPending?.(false);
      setPickKey((k) => k + 1);
      toast({ title: t.photoSaved, tone: "success" });
    });
  return (
    <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
      <p className="text-sm text-muted">{t.photoIntro}</p>
      <div className="flex items-center gap-4">
        {image.preview ? (
          <img src={image.preview} alt={t.photoPreview} className="size-20 rounded-full border border-border object-cover" />
        ) : (
          <PlayerAvatar slug={slug} name={name} image={photoUrl} className="size-20 text-lg" />
        )}
        {!photoUrl && !image.preview && <p className="text-sm text-muted">{t.photoNone}</p>}
      </div>
      <ImageField key={pickKey} label={t.photoFile} error={image.error} onPick={pick} />
      <FormError>{uploadError}</FormError>
      <div className="flex flex-wrap justify-end gap-2">
        {photoUrl && (
          <Button variant="danger" className="sm:mr-auto" disabled={uploading} onClick={() => setConfirming(true)}>
            {t.photoRemove}
          </Button>
        )}
        <Button type="submit" disabled={!image.file || uploading} aria-busy={uploading || undefined}>
          <ImageUp />
          {t.photoUpload}
        </Button>
      </div>
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog
            title={t.photoRemoveConfirm}
            description={t.photoRemoveHint}
            action={t.photoRemove}
            pending={removing}
            error={removeError}
            onConfirm={() =>
              remove(() => {
                setConfirming(false);
                toast({ title: t.photoRemoved, tone: "success" });
              })
            }
          />
        )}
      </Dialog>
    </form>
  );
}
