import { useMutation } from "@tanstack/react-query";
import type { ContactTopic } from "./adminAnalytics";
import { postJSON } from "./client";

export type ContactRequest = {
  topic: ContactTopic;
  name: string;
  email: string;
  team: string;
  message: string;
  // The honeypot: hidden, so only bots fill it in.
  website: string;
};

export const useSendContact = () => useMutation({ mutationFn: (v: ContactRequest) => postJSON<{ ok: boolean }>("/api/public/contact", v) });
