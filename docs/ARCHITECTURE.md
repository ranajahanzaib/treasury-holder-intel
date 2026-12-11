# Architecture

## Current implementation

```text
Browser dashboard (Next.js static export)
  ├─ optional direct, read-only RPC scan (session memory)
  └─ no published fund observations until registry verification

Persistent host
  └─ treasury-verifier Go CLI → Ethereum JSON-RPC → PostgreSQL
                                      ├─ raw Transfer logs
                                      ├─ decoded transfers
                                      ├─ reconstructed address balances
                                      └─ atomic per-range checkpoints
```

PostgreSQL owns the canonical indexer data. `apps/web/out` is a static Next.js export and does not require a Next server at runtime. The browser scan is an independent convenience path; it does not publish into PostgreSQL.

## Trust boundaries

- The operator selected Ethereum RPC endpoint supplies chain data. The indexer requires chain ID 1, finalized block tags, contract code, historical logs, and historical `totalSupply()` calls.
- Only ERC-20 `Transfer(address,address,uint256)` logs are replayed. A successful reconciliation is necessary for the indexed range but does not prove the token's legal identity, transfer eligibility, NAV, redemption terms, or beneficial ownership.
- Database fund rows default to `unverified`. Registry candidates may remain `in_review`; deployment evidence must be verified before a deployment is presented as a supported fund.
- PostgreSQL is the source of truth. Cloudflare D1/R2 publication has not been implemented.

## Planned boundaries

The next separable services are fund registry and evidence packages, daily analytics, issuer document ingestion, verification adapters, publication, and API. They must consume finalized, reconciled PostgreSQL state and preserve the provenance fields described in [the evidence model](EVIDENCE_MODEL.md).
