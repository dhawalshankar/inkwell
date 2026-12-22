import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { BillingStatus } from "./adminBilling";
import type { Answers, Question, SurveyState } from "./adminSurveys";
import { getJSON, postJSON } from "./client";
import type { TableFormat } from "./table";

export type ManagerSurvey = {
  id: number;
  title: string;
  intro: string;
  questions: Question[];
  state: Exclude<SurveyState, "draft">;
  closesAt: string | null;
  answers: Answers | null;
  submittedAt: string | null;
};

export type ManagerBilling = {
  season: { id: number; name: string } | null;
  format: TableFormat;
  // Null while the team isn't entered in the season.
  division: number | null;
  status: BillingStatus | null;
  amountCents: number | null;
  paidOn: string | null;
  note: string | null;
  dueOn: string | null;
  overdue: boolean;
};

const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}`;

const surveysKey = (slug: string) => ["manager", "team", slug, "surveys"] as const;

export function useManagerSurveys(slug: string) {
  return useQuery({
    queryKey: surveysKey(slug),
    queryFn: ({ signal }) => getJSON<{ surveys: ManagerSurvey[] }>(`${base(slug)}/surveys`, signal),
  });
}

export function useAnswerSurvey(slug: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, answers }: { id: number; answers: Answers }) => postJSON<ManagerSurvey>(`${base(slug)}/surveys/${id}`, { answers }),
    onSuccess: () => void client.invalidateQueries({ queryKey: surveysKey(slug) }),
  });
}

export function useManagerBilling(slug: string) {
  return useQuery({
    queryKey: ["manager", "team", slug, "billing"],
    queryFn: ({ signal }) => getJSON<ManagerBilling>(`${base(slug)}/billing`, signal),
  });
}
