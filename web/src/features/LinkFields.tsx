import { fieldError } from "../api/client";
import { Field } from "../ui";

// LinkFields are the https links of a profile, one field each, named by key
// so the API's field errors land at them.
export function LinkFields<K extends string>({
  title,
  keys,
  labels,
  values,
  onChange,
  error,
  hint,
}: {
  title: string;
  keys: readonly K[];
  labels: Record<K, string>;
  values: Record<K, string>;
  onChange: (key: K, value: string) => void;
  error: Error | null;
  hint?: string;
}) {
  return (
    <fieldset className="flex flex-col gap-3">
      <legend className="mb-1 text-sm font-semibold">{title}</legend>
      {hint && <p className="text-xs text-muted">{hint}</p>}
      <div className="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-2">
        {keys.map((k) => (
          <Field
            key={k}
            label={labels[k]}
            type="url"
            inputMode="url"
            placeholder="https://"
            maxLength={300}
            value={values[k]}
            error={fieldError(error, k)}
            onChange={(e) => onChange(k, e.target.value)}
          />
        ))}
      </div>
    </fieldset>
  );
}
