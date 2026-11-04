import { Tooltip as T } from "radix-ui";
import type { ReactElement, ReactNode } from "react";

export function Tooltip({ content, children }: { content: ReactNode; children: ReactElement }) {
  return (
    <T.Root>
      <T.Trigger asChild>{children}</T.Trigger>
      <T.Portal>
        <T.Content
          sideOffset={6}
          className="z-50 animate-fade-in rounded-md bg-text px-2 py-1 text-xs text-bg shadow-card"
        >
          {content}
        </T.Content>
      </T.Portal>
    </T.Root>
  );
}
