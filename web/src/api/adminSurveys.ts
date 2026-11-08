import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type QuestionKind = "text" | "choice" | "multi" | "yesno";

export type Question = { id: string; kind: QuestionKind; label: string; options: string[]; required: boolean };

export type SurveyState = "draft" | "open" | "closed";

export type Answers = Record<string, string | string[] | boolean>;

export type Survey = {
  id: number;
  season: { id: number; name: string } | null;
  title: string;
  intro: string;
  questions: Question[];
  opensAt: string | null;
  closesAt: string | null;
  state: SurveyState;
  responses: number;
  audience: number;
};

export type SurveySettings = {
  season: number | null;
  title: string;
  intro: string;
  // A new question has no id yet; the server assigns one.
  questions: (Omit<Question, "id"> & { id?: string })[];
  closesAt: string | null;
};

export type AdminSurveys = { surveys: Survey[]; seasons: { id: number; name: string; current: boolean }[] };

export type SurveyResponses = {
  survey: Survey;
  responses: { team: { slug: string; name: string }; submittedAt: string; submittedBy: string | null; answers: Answers }[];
  missing: { slug: string; name: string }[];
};

const key = ["admin", "surveys"] as const;

export function useAdminSurveys() {
  return useQuery({ queryKey: key, queryFn: ({ signal }) => getJSON<AdminSurveys>("/api/admin/surveys", signal) });
}

export function useSurveyResponses(id: number) {
  return useQuery({
    queryKey: [...key, id, "responses"],
    queryFn: ({ signal }) => getJSON<SurveyResponses>(`/api/admin/surveys/${id}/responses`, signal),
  });
}

function useSurveyMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => void client.invalidateQueries({ queryKey: key }) });
}

export const useCreateSurvey = () => useSurveyMutation((v: SurveySettings) => postJSON<Survey>("/api/admin/surveys", v));

export const useUpdateSurvey = () => useSurveyMutation(({ id, ...v }: SurveySettings & { id: number }) => postJSON<Survey>(`/api/admin/surveys/${id}`, v));

export const useOpenSurvey = () => useSurveyMutation((id: number) => postJSON<Survey>(`/api/admin/surveys/${id}/open`, {}));

export const useCloseSurvey = () => useSurveyMutation((id: number) => postJSON<Survey>(`/api/admin/surveys/${id}/close`, {}));

export const useDeleteSurvey = () => useSurveyMutation((id: number) => postJSON<null>(`/api/admin/surveys/${id}/delete`, {}));
