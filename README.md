# TreasuryLens

**Verify the asset. Understand the exit.**

TreasuryLens is an independent, evidence-driven workbench for examining tokenized U.S. Treasury assets. Its guiding question is whether a token holder can exit and what public evidence supports that conclusion.

![TreasuryLens Market Overview with reconciled ERC-20 holder snapshot](docs/screenshots/overview.png)

_TreasuryLens dashboard after a read-only ERC-20 `Transfer` scan reconciles against on-chain `totalSupply()` at a finalized Ethereum block._

## Overview

This repository provides a responsive Next.js dashboard, a browser-based read-only ERC-20 scanner, a persistent Go indexer (`treasury-verifier`) for standard `Transfer` histories, and a versioned evidence registry.

- **Evidence over assumptions:** The BENJI Ethereum candidate is listed as `in_review`; its issuer-listed address has been checked against current on-chain metadata, while its deployment block and contract capabilities remain unverified. An ad hoc token scan is labelled unclassified and does not establish that a contract represents a fund.
- **Browser-based read-only scan:** Requests finalized blocks and `Transfer` logs directly from an Ethereum JSON-RPC endpoint entered in the browser, replays events with arbitrary-precision integers (`BigInt`), checks `totalSupply()`, and withholds results when supply does not reconcile or the finalized block hash changes during the scan.
- **Persistent Go indexer:** Syncs finalized ranges to PostgreSQL, adapts block ranges to provider limits, commits each range and checkpoint atomically, and replays a contract from its configured deployment block after checkpoint reorganization.

## Screenshots

### Initial Unverified State

![Unverified initial state](docs/screenshots/unverified-state.png)

*Unknown stays unknown: no illustrative figures are shown before a verified snapshot.*

### Scan Workbench & Holder Table

![Read-only RPC scan workbench and holder table](docs/screenshots/scan-workbench.png)

*Filterable holder reconstruction, CSV export, and browser-local RPC scan form.*

### Methodology & Evidence Drawer

![Methodology and evidence drawer](docs/screenshots/evidence-drawer.png)

*Side panel detailing direct chain observations, deterministic derivation, and scope limits.*

## Run locally

Requirements: Node.js 22 or later, pnpm 12, Go (version declared in `go.mod`), and Docker Compose for PostgreSQL.

```sh
cp .env.example .env
docker compose up -d postgres
make bootstrap
make migrate
make dev
```

Open [http://localhost:3000](http://localhost:3000). The dashboard does not present any verified fund deployments; BENJI remains an evidence-backed candidate under review. To scan a token, enter an Ethereum JSON-RPC endpoint, token contract address, and its deployment block in the read-only workbench. The endpoint is used directly by your browser and is not sent to a TreasuryLens server.

### Static production bundle

```sh
pnpm build
```

Next.js writes the static export to `apps/web/out`, suitable for static hosting. Because the RPC scanner runs in the visitor's browser, the selected endpoint must permit browser CORS requests.

## Persistent indexer CLI

Build the persistent indexer CLI with `make indexer` (or `go build -o bin/treasury-verifier ./services/indexer`). Run it only with a contract address and deployment block supported by reviewed evidence:

```sh
bin/treasury-verifier index \
  --rpc-url "$ETHEREUM_RPC_URL" \
  --database-url "$DATABASE_URL" \
  --address 0x... \
  --deployment-block 12345678

bin/treasury-verifier status
```

The CLI accepts Ethereum mainnet only, requires finalized-block support, resumes from its database checkpoint, and does not advance a range unless balances reconcile with `totalSupply()` at that block. See [docs/INDEXER.md](docs/INDEXER.md).

## Testing and validation

Run the accounting unit tests, linter, TypeScript typecheck, Go tests, and fund registry validation:

```sh
pnpm test
pnpm lint
pnpm typecheck
pnpm registry:check
go test ./...
```

Or run the combined targets via `make test` and `make lint`.

## Methodology and limitations

- Holder balances are reconstructed from ERC-20 `Transfer` logs starting at the supplied deployment block, ordered by block and log index.
- The zero address is excluded from positive-balance holder counts.
- Token values use integer base units and the on-chain `decimals()` result. No floating point is used for balances.
- Top-ten concentration is the sum of the ten largest reconstructed address balances divided by on-chain total supply.
- A supply mismatch, incomplete range, unsupported RPC method, or inconsistent finalized block prevents a result from being marked reconciled.
- Address counts are not beneficial-owner counts. Operational labels, investor eligibility, liquidity, redemption capacity, NAV, and yield are not inferred.
- The RPC operator is a data dependency. For reproducibility, record the provider, snapshot block, and displayed block hash when conducting research.

The current release does not provide fund-specific nonstandard accounting, daily time series, issuer NAV or yield ingestion, contract capability analysis, redemption queue reconstruction, or public API publication. Rebasing and other nonstandard tokens are outside the scan's verified scope.

The persistent indexer keeps its PostgreSQL history separate from the browser scan. See the [architecture](docs/ARCHITECTURE.md) and [known limitations](docs/KNOWN_LIMITATIONS.md) for current coverage.

The dashboard marks unavailable observations as unavailable rather than zero. It is a research tool, not investment, legal, tax, or accounting advice. It never requests a wallet, signature, or transaction.

Registry candidates and the verification workflow are documented in [`config/funds`](config/funds/README.md). Run `pnpm registry:check` to validate candidate consistency and prevent promoting a fund with an unverified deployment.

## Primary references

- [Ethereum JSON-RPC](https://ethereum.org/developers/docs/apis/json-rpc/)
- [ERC-20](https://eips.ethereum.org/EIPS/eip-20)
- [U.S. Treasury interest rate statistics](https://home.treasury.gov/resource-center/data-chart-center/interest-rates)
- [Next.js static exports](https://nextjs.org/docs/app/guides/static-exports)

## License & Custom Work

[![Hire me](https://img.shields.io/badge/Open%20to%20work-work%40withrana.com-brightgreen)](mailto:work@withrana.com) [![LinkedIn](https://img.shields.io/badge/LinkedIn-workwithrana-0A66C2?style=flat&logo=linkedin&logoColor=white)](https://www.linkedin.com/in/workwithrana)
[![Upwork](https://img.shields.io/badge/Upwork-Hire%20Me-14A800?style=flat&logo=upwork&logoColor=white)](https://www.upwork.com/freelancers/~01bbcf6edb91a8df5f)
[![Contra](https://img.shields.io/badge/Contra-Hire%20Me-000000?style=flat)](https://contra.com/ranajahanzaib/)

**License:** MIT, see [LICENSE](LICENSE). Free for personal, academic, and commercial use.

**Author:** Rana Jahanzaib

**Need this built for your stack?** Email me what you're working on: work@withrana.com
