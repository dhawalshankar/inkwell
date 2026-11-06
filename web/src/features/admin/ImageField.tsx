import { useEffect, useId, useState } from "react";
import { de } from "../../i18n/de";

const t = de.admin.image;

// What the API takes (api/admin_teams.go, maxLogoUpload); it checks again.
export const imageTypes = ["image/png", "image/jpeg", "image/webp", "image/gif"];
export const maxImageBytes = 8 << 20;

export function checkImage(file: File): string | undefined {
  if (!imageTypes.includes(file.type)) return t.wrongType;
  if (file.size > maxImageBytes) return t.tooLarge(Math.round(maxImageBytes / (1 << 20)));
}

// useImagePick is the picked file once it passes checkImage, its preview URL
// and why it didn't pass.
export function useImagePick() {
  const [file, setFile] = useState<File | null>(null);
  const [error, setError] = useState<string>();
  const [preview, setPreview] = useState<string | null>(null);
  useEffect(() => {
    if (!file) return setPreview(null);
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);
  const pick = (f: File | null) => {
    const problem = f ? checkImage(f) : undefined;
    setError(problem);
    setFile(problem ? null : f);
  };
  return { file, preview, error, pick, clear: () => pick(null) };
}

// ImageField is the file input for an image. Its key is reset after an
// upload, so the same file can be picked again.
export function ImageField({ label, error, onPick }: { label: string; error?: string; onPick: (file: File | null) => void }) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <input
        id={id}
        type="file"
        accept={imageTypes.join(",")}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : `${id}-hint`}
        className="text-sm file:mr-3 file:rounded-lg file:border file:border-border file:bg-surface-2 file:px-3 file:py-2 file:text-sm file:font-medium"
        onChange={(e) => onPick(e.target.files?.[0] ?? null)}
      />
      {error ? (
        <p id={`${id}-error`} role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : (
        <p id={`${id}-hint`} className="text-xs text-muted">
          {t.hint(Math.round(maxImageBytes / (1 << 20)))}
        </p>
      )}
    </div>
  );
}
