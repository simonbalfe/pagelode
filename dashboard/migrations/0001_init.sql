CREATE TABLE signals (
  name TEXT PRIMARY KEY,
  status TEXT NOT NULL CHECK (status IN ('collecting', 'debug', 'proposed', 'review', 'thinking', 'archived')),
  description TEXT,
  reason TEXT,
  client_note TEXT,
  next_step TEXT,
  method_type TEXT CHECK (method_type IN ('rules', 'vendor_match', 'dns', 'rules_then_ai', 'ai_prefilter', 'ai', 'outside_lookup')),
  method TEXT
);
CREATE INDEX signals_status ON signals (status);

CREATE TABLE facts (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name TEXT NOT NULL REFERENCES signals (name),
  section TEXT NOT NULL,
  field TEXT NOT NULL,
  value TEXT NOT NULL
);
CREATE INDEX facts_name ON facts (name);

CREATE TABLE runs (
  run_id TEXT PRIMARY KEY,
  created_at TEXT NOT NULL,
  saved_at TEXT NOT NULL,
  detector_version TEXT NOT NULL,
  git_commit TEXT,
  git_dirty INTEGER,
  seed INTEGER NOT NULL,
  random_sites INTEGER NOT NULL,
  flagged_sites INTEGER NOT NULL,
  state_sites INTEGER NOT NULL,
  models TEXT NOT NULL,
  definition_versions TEXT NOT NULL,
  judge_system TEXT,
  sites INTEGER NOT NULL,
  cost_usd DOUBLE PRECISION NOT NULL,
  archive_key TEXT NOT NULL,
  archive_sha256 TEXT NOT NULL,
  archive_bytes BIGINT NOT NULL
);

CREATE TABLE run_files (
  run_id TEXT NOT NULL,
  path TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  bytes BIGINT NOT NULL,
  PRIMARY KEY (run_id, path)
);

CREATE TABLE run_archive_parts (
  run_id TEXT NOT NULL,
  part INTEGER NOT NULL,
  object_key TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  bytes BIGINT NOT NULL,
  PRIMARY KEY (run_id, part)
);

CREATE TABLE run_pages (
  run_id TEXT NOT NULL,
  page_id TEXT NOT NULL,
  company_id TEXT NOT NULL,
  url TEXT,
  page_type TEXT,
  http_status INTEGER,
  content_hash TEXT,
  html_path TEXT,
  PRIMARY KEY (run_id, page_id)
);

CREATE TABLE judge_calls (
  run_id TEXT NOT NULL,
  company_id TEXT NOT NULL,
  route TEXT NOT NULL,
  model TEXT NOT NULL,
  cost DOUBLE PRECISION NOT NULL,
  error TEXT,
  prompt_sha256 TEXT,
  answers TEXT,
  at TEXT NOT NULL,
  PRIMARY KEY (run_id, company_id, route, model)
);
CREATE INDEX judge_calls_prompt ON judge_calls (prompt_sha256);

CREATE TABLE results (
  run_id TEXT NOT NULL,
  company_id TEXT NOT NULL,
  website TEXT NOT NULL,
  attribute TEXT NOT NULL,
  route TEXT NOT NULL,
  random INTEGER NOT NULL,
  detector TEXT,
  rules TEXT,
  judges TEXT,
  decision_status TEXT NOT NULL,
  decision_source TEXT NOT NULL,
  gold TEXT,
  disputed TEXT,
  outcomes TEXT NOT NULL,
  tp INTEGER NOT NULL,
  fp INTEGER NOT NULL,
  fn INTEGER NOT NULL,
  tn INTEGER NOT NULL,
  PRIMARY KEY (run_id, company_id, attribute)
);
CREATE INDEX results_attribute ON results (attribute, run_id);

CREATE TABLE scorecards (
  run_id TEXT NOT NULL,
  attribute TEXT NOT NULL,
  route TEXT NOT NULL,
  health TEXT NOT NULL,
  precision DOUBLE PRECISION,
  precision_low DOUBLE PRECISION,
  precision_high DOUBLE PRECISION,
  precision_n INTEGER,
  recall DOUBLE PRECISION,
  recall_low DOUBLE PRECISION,
  recall_high DOUBLE PRECISION,
  recall_n INTEGER,
  tp INTEGER NOT NULL,
  fp INTEGER NOT NULL,
  fn INTEGER NOT NULL,
  tn INTEGER NOT NULL,
  outcomes TEXT NOT NULL,
  PRIMARY KEY (run_id, attribute)
);
CREATE INDEX scorecards_attribute ON scorecards (attribute, run_id);

CREATE TABLE rule_scores (
  run_id TEXT NOT NULL,
  attribute TEXT NOT NULL,
  rule TEXT NOT NULL,
  tp INTEGER NOT NULL,
  fp INTEGER NOT NULL,
  PRIMARY KEY (run_id, attribute, rule)
);

CREATE TABLE batches (
  batch_id TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  sites INTEGER NOT NULL,
  llm INTEGER NOT NULL,
  created_at TEXT,
  started_at TEXT,
  finished_at TEXT,
  r2_prefix TEXT NOT NULL,
  saved_at TEXT NOT NULL
);

CREATE TABLE sites (
  batch_id TEXT NOT NULL,
  company_id TEXT NOT NULL,
  website TEXT,
  crawl_status TEXT,
  is_live INTEGER,
  http_status INTEGER,
  final_domain TEXT,
  pages_crawled INTEGER,
  data TEXT NOT NULL,
  PRIMARY KEY (batch_id, company_id)
);
CREATE INDEX sites_status ON sites (batch_id, crawl_status);

CREATE TABLE signal_values (
  batch_id TEXT NOT NULL,
  company_id TEXT NOT NULL,
  signal TEXT NOT NULL,
  value TEXT,
  confidence TEXT,
  method TEXT,
  null_reason TEXT,
  evidence TEXT,
  detector_version TEXT,
  PRIMARY KEY (batch_id, company_id, signal)
);
CREATE INDEX signal_values_signal ON signal_values (batch_id, signal);
