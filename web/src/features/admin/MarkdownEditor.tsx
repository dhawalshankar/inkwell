import { useId } from "react";
import { fieldError } from "../../api/client";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../ui";
import { Markdown } from "../Markdown";

const t = de.admin.markdownEditor;

// MarkdownEditor is a textarea with a live preview tab, rendered by the same
// Markdown component the public pages use.
export function MarkdownEditor({
  label,
  value,
  onChange,
  max,
  error,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  max: number;
  error?: Error | null;
}) {
  const id = useId();
  const message = fieldError(error, "body");
  return (
    <Tabs defaultValue="write" className="flex flex-col gap-1">
      <div className="flex items-end justify-between gap-2">
        <label htmlFor={id} className="text-sm font-medium">
          {label}
        </label>
        <TabsList>
          <TabsTrigger value="write">{t.write}</TabsTrigger>
          <TabsTrigger value="preview">{t.preview}</TabsTrigger>
        </TabsList>
      </div>
      <TabsContent value="write" className="mt-0">
        <textarea
          id={id}
          rows={14}
          value={value}
          aria-invalid={message ? true : undefined}
          onChange={(e) => onChange(e.target.value)}
          className={cn(
            "min-h-48 w-full rounded-lg border bg-surface p-3 font-mono text-sm hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent",
            message ? "border-danger" : "border-border",
          )}
        />
      </TabsContent>
      <TabsContent value="preview" className="mt-0 max-h-96 min-h-48 overflow-y-auto rounded-lg border border-border p-3">
        {value.trim() === "" ? <p className="text-sm text-muted">{t.previewEmpty}</p> : <Markdown source={value} />}
      </TabsContent>
      <p className="text-xs text-muted">{t.help}</p>
      <p className={cn("text-xs", [...value].length > max ? "text-danger" : "text-muted")}>{t.count([...value].length, max)}</p>
      {message && (
        <p role="alert" className="text-xs text-danger">
          {message}
        </p>
      )}
    </Tabs>
  );
}
