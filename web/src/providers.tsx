import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Tooltip } from "radix-ui";
import type { ReactNode } from "react";
import { isClientError } from "./api/client";
import { ToastProvider } from "./ui/Toast";

export function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        // Public GETs revalidate cheaply via ETag, so data may go stale quickly.
        staleTime: 15_000,
        retry: (failures, err) => !isClientError(err) && failures < 2,
      },
    },
  });
}

export function Providers({ client, children }: { client: QueryClient; children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>
      <Tooltip.Provider delayDuration={300}>
        <ToastProvider>{children}</ToastProvider>
      </Tooltip.Provider>
    </QueryClientProvider>
  );
}
