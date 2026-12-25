export type Row = Record<string, unknown>;

export type Proof = {
  url?: string;
  snippet?: string;
  rule?: string;
  matched?: string;
  source_url?: string;
  source_page_type?: string;
  region?: string;
};

export type Evidence = {
  company_id: string;
  attribute: string;
  confidence: string;
  method: string;
  evidence: Proof[] | null;
  null_reason?: string;
};

export type Site = {
  company_id: string;
  website: string;
  crawl_status: string;
  last_error?: string;
  is_live: boolean | null;
  http_status?: number;
  final_url?: string;
  redirect_type?: string;
  is_parked_domain: boolean | null;
  parked_vendor?: string;
  has_js_rendering: boolean | null;
  has_antibot_software: boolean | null;
  antibot_vendor?: string;
  has_cloudflare: boolean | null;
  pages_found: number;
  pages_crawled: number;
  site_language?: string;
};

export type Page = {
  page_id: string;
  company_id: string;
  page_type: string;
  page_types?: string[];
  requested_url: string;
  final_url?: string;
  http_status?: number;
  fetch_method: string;
  fetch_ms: number;
  title?: string;
  word_count: number;
  error?: string;
};

export type Link = {
  company_id: string;
  url_normalized: string;
  anchor_text?: string;
  region: string;
  is_internal: boolean;
  matched_page_types?: string[];
  selected_for_crawl: boolean;
  seen_on_pages: number;
};

export type BatchStatus = "queued" | "running" | "done" | "failed";

export type Batch = {
  id: string;
  status: BatchStatus;
  sites: number;
  llm: boolean;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  error?: string;
  saved?: boolean;
};

export type BatchProgress = Batch & { crawled: number; detected: number };

export type Data = {
  batch: BatchProgress;
  sites: Site[];
  attributes: Row[];
  page_type_counts: Record<string, number>;
};

export type SiteDetailData = {
  site: Row;
  pages: Page[];
  evidence: Evidence[];
};

export type View = "table" | "explore";
