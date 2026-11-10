import { useEffect, useRef } from "react";
import { useSearchParams } from "react-router";
import { useToast } from "../ui";

// Twitch's OAuth callback lands on a page with ?twitch=ok|error; it's said
// once and dropped from the URL.
export function useTwitchResult(texts: { ok: string; error: string }) {
  const [params, setParams] = useSearchParams();
  const toast = useToast();
  const shown = useRef(false);
  const result = params.get("twitch");
  useEffect(() => {
    if (!result || shown.current) return;
    shown.current = true;
    toast(result === "ok" ? { title: texts.ok, tone: "success" } : { title: texts.error, tone: "danger" });
    const next = new URLSearchParams(params);
    next.delete("twitch");
    setParams(next, { replace: true });
  }, [result, params, setParams, toast, texts]);
}
