CREATE TABLE IF NOT EXISTS chains (
  chain_id BIGINT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO chains(chain_id, name) VALUES (1, 'Ethereum mainnet')
ON CONFLICT (chain_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS funds (
  id TEXT PRIMARY KEY,
  product_name TEXT NOT NULL,
  legal_name TEXT,
  symbol TEXT,
  issuer TEXT,
  asset_structure TEXT,
  jurisdiction TEXT,
  verification_status TEXT NOT NULL DEFAULT 'unverified'
    CHECK (verification_status IN ('unverified','in_review','verified','rejected')),
  verified_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS fund_deployments (
  id BIGSERIAL PRIMARY KEY,
  fund_id TEXT NOT NULL REFERENCES funds(id),
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  contract_address BYTEA NOT NULL CHECK (octet_length(contract_address) = 20),
  deployment_block NUMERIC(78,0) NOT NULL CHECK (deployment_block >= 0),
  token_decimals SMALLINT CHECK (token_decimals BETWEEN 0 AND 36),
  accounting_model TEXT CHECK (accounting_model IN ('fixed_nav_distributions','appreciating_nav','rebasing','accumulating_share','custom')),
  evidence_status TEXT NOT NULL DEFAULT 'unverified'
    CHECK (evidence_status IN ('unverified','conflicting','reviewed','verified')),
  evidence JSONB NOT NULL DEFAULT '[]'::jsonb,
  UNIQUE(chain_id, contract_address),
  UNIQUE(fund_id, chain_id, contract_address)
);

CREATE TABLE IF NOT EXISTS indexer_checkpoints (
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  contract_address BYTEA NOT NULL CHECK (octet_length(contract_address) = 20),
  deployment_block NUMERIC(78,0) NOT NULL CHECK (deployment_block >= 0),
  next_block NUMERIC(78,0) NOT NULL CHECK (next_block >= deployment_block),
  finalized_block NUMERIC(78,0),
  finalized_block_hash BYTEA CHECK (finalized_block_hash IS NULL OR octet_length(finalized_block_hash) = 32),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY(chain_id, contract_address)
);

CREATE TABLE IF NOT EXISTS indexed_blocks (
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  block_number NUMERIC(78,0) NOT NULL,
  block_hash BYTEA NOT NULL CHECK (octet_length(block_hash) = 32),
  parent_hash BYTEA NOT NULL CHECK (octet_length(parent_hash) = 32),
  block_time TIMESTAMPTZ NOT NULL,
  PRIMARY KEY(chain_id, block_number),
  UNIQUE(chain_id, block_hash)
);

CREATE TABLE IF NOT EXISTS raw_event_logs (
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  contract_address BYTEA NOT NULL CHECK (octet_length(contract_address) = 20),
  block_number NUMERIC(78,0) NOT NULL,
  block_hash BYTEA NOT NULL CHECK (octet_length(block_hash) = 32),
  transaction_hash BYTEA NOT NULL CHECK (octet_length(transaction_hash) = 32),
  transaction_index BIGINT NOT NULL,
  log_index BIGINT NOT NULL,
  topics JSONB NOT NULL,
  data BYTEA NOT NULL,
  observed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY(chain_id, block_hash, transaction_hash, log_index)
);

CREATE INDEX IF NOT EXISTS raw_event_logs_contract_height_idx
  ON raw_event_logs(chain_id, contract_address, block_number, log_index);

CREATE TABLE IF NOT EXISTS token_transfers (
  chain_id BIGINT NOT NULL,
  block_hash BYTEA NOT NULL,
  transaction_hash BYTEA NOT NULL,
  log_index BIGINT NOT NULL,
  contract_address BYTEA NOT NULL CHECK (octet_length(contract_address) = 20),
  block_number NUMERIC(78,0) NOT NULL,
  from_address BYTEA NOT NULL CHECK (octet_length(from_address) = 20),
  to_address BYTEA NOT NULL CHECK (octet_length(to_address) = 20),
  amount NUMERIC(78,0) NOT NULL CHECK (amount >= 0),
  PRIMARY KEY(chain_id, block_hash, transaction_hash, log_index),
  FOREIGN KEY(chain_id, block_hash, transaction_hash, log_index)
    REFERENCES raw_event_logs(chain_id, block_hash, transaction_hash, log_index)
    ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS token_transfers_contract_height_idx
  ON token_transfers(chain_id, contract_address, block_number, log_index);
CREATE INDEX IF NOT EXISTS token_transfers_from_idx
  ON token_transfers(chain_id, contract_address, from_address, block_number DESC);
CREATE INDEX IF NOT EXISTS token_transfers_to_idx
  ON token_transfers(chain_id, contract_address, to_address, block_number DESC);

CREATE TABLE IF NOT EXISTS holder_balances (
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  contract_address BYTEA NOT NULL CHECK (octet_length(contract_address) = 20),
  holder_address BYTEA NOT NULL CHECK (octet_length(holder_address) = 20),
  balance NUMERIC(78,0) NOT NULL CHECK (balance >= 0),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY(chain_id, contract_address, holder_address)
);

CREATE INDEX IF NOT EXISTS holder_balances_rank_idx
  ON holder_balances(chain_id, contract_address, balance DESC)
  WHERE balance > 0;

CREATE TABLE IF NOT EXISTS ingestion_runs (
  id BIGSERIAL PRIMARY KEY,
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  contract_address BYTEA NOT NULL CHECK (octet_length(contract_address) = 20),
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  completed_at TIMESTAMPTZ,
  from_block NUMERIC(78,0) NOT NULL,
  to_block NUMERIC(78,0),
  logs_ingested BIGINT NOT NULL DEFAULT 0,
  status TEXT NOT NULL CHECK (status IN ('running','complete','failed','interrupted')),
  error_message TEXT
);

CREATE INDEX IF NOT EXISTS ingestion_runs_recent_idx
  ON ingestion_runs(chain_id, contract_address, started_at DESC);

CREATE TABLE IF NOT EXISTS data_quality_findings (
  id BIGSERIAL PRIMARY KEY,
  chain_id BIGINT NOT NULL REFERENCES chains(chain_id),
  contract_address BYTEA CHECK (contract_address IS NULL OR octet_length(contract_address) = 20),
  finding_type TEXT NOT NULL,
  severity TEXT NOT NULL CHECK (severity IN ('info','warning','error','critical')),
  block_number NUMERIC(78,0),
  expected_value NUMERIC(78,0),
  observed_value NUMERIC(78,0),
  details JSONB NOT NULL DEFAULT '{}'::jsonb,
  observed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at TIMESTAMPTZ
);
