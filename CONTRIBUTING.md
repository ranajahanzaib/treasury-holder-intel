# Contributing

Contributions to TreasuryLens are welcome. Before opening a pull request, review the [project limitations](docs/KNOWN_LIMITATIONS.md), [holder accounting methodology](docs/HOLDER_ACCOUNTING.md), and [security policy](.github/SECURITY.md).

## Development setup

Requirements: Node.js 22 or later, pnpm 12, Go (the version declared in `go.mod`), and Docker Compose for PostgreSQL integration work.

```sh
cp .env.example .env
make bootstrap
docker compose up -d postgres
make migrate
```

Run the checks relevant to your change:

```sh
pnpm registry:check
make test
make lint
make typecheck
make build
```

PostgreSQL integration tests run when `TEST_DATABASE_URL` is set. The web app uses static export; do not add server-only runtime requirements without updating the deployment architecture and documentation.

## Contribution guidelines

- Preserve the distinction between on-chain observations, issuer disclosures, derived metrics, and unknown values.
- Do not add fund addresses or capabilities without cited evidence and direct on-chain verification.
- Use integer or decimal arithmetic for token and financial values; avoid floating-point canonical accounting.
- Add or update tests for behavior changes and document material scope or methodology changes.
- Never commit credentials, private data, generated build output, or local database files.
- Describe the problem, implementation, validation performed, and any known limitations in the pull request.

For defects or feature proposals, use the repository's [issue templates](https://github.com/ranajahanzaib/treasury-holder-intel/issues/new/choose). Please search existing issues first when practical.
