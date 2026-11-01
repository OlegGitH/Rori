export type ScienceSource = { id: string; title: string; url: string; publisher: string; published_date: string; access: "full_text" | "abstract_only" | "announcement_only" | "restricted"; kind: "paper" | "announcement" | "background"; note: string };
export type ScienceSection = { id: string; title: string; body: string; kind: "reported" | "background" | "analysis"; source_ids: string[] };
export type ScienceArticle = {
  id: string; ref: string; slug: string; project_id: string; version: number; version_id: string; created_at: string; word_count: number; reading_minutes: number; editorial_status: "review_pending" | "verified" | "rejected" | "published" | "withdrawn"; content_hash: string;
  content: { title: string; summary: string; discipline: string; format: "feature" | "brief"; maturity: string; why_important: string; limitations: string; watch_next: string; checked_at: string; sections: ScienceSection[]; sources: ScienceSource[] };
};
export type ScienceEdition = { items: ScienceArticle[]; editorial_status: string };
