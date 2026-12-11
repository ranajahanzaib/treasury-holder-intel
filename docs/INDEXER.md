# Ethereum indexer

`services/indexer` builds the `treasury-verifier` CLI. It is a persistent-host worker, not a Cloudflare Worker.

## Commands

```sh
cp .env.example .env
docker compose up -d postgres
make migrate
make indexer
bin/treasury-verifier status
bin/treasury-verifier index \
  --rpc-url "$ETHEREUM_RPC_URL" \
  --database-url "$DATABASE_URL" \
  --address 0x... \
  --deployment-block 12345678
```

The address and deployment block must come from independently reviewed evidence. Do not use a remembered or explorer-only address as a verified fund deployment. The current registry has no verified products, so an ad hoc scan is not automatically linked to a fund.

## Processing guarantees

- Refuses non-mainnet chain IDs and providers without finalized block support.
- Confirms that the contract has bytecode and reads only through the finalized head.
- Fetches Transfer logs with adaptive block-range splitting, retries, exponential backoff, and jitter.
- Validates event block hashes against canonical headers.
- Writes raw logs, decoded transfers, holder balance deltas, supply reconciliation, and checkpoint changes in one database transaction per block range.
- Uses the event key `(chain_id, block_hash, transaction_hash, log_index)` for idempotence.
- Persists completed ranges before moving the checkpoint; interruption resumes at the next block.
- On a changed stored checkpoint hash, deletes the affected token's derived rows and replays from its configured deployment block.
- Reconciles the address-balance sum against `totalSupply()` at each range end. A mismatch rolls back that range and records a critical data quality finding.
- Serializes concurrent work for the same chain and contract with a PostgreSQL advisory lock.

## Limits

This release does not implement provider failover, archive-node capability discovery, parallel range fetching, receipt-based classification, rebase adapters, or multi-contract fund configuration. Full replay is the reorganization recovery strategy, so recovery cost grows with indexed history. Historical `eth_call` support is required for per-range supply checks. Only standard Transfer accounting is accepted; nonstandard tokens should fail reconciliation rather than be published as complete.
