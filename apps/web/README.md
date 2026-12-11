# TreasuryLens web application

This directory contains the Next.js App Router interface. The site is exported as static files and can be served by any static host. The optional Ethereum scan runs in the visitor's browser and sends read-only JSON-RPC requests to the endpoint they enter.

From the repository root:

```sh
pnpm dev
pnpm --filter web lint
pnpm --filter web exec tsc --noEmit
pnpm build
```

See the root [README](../../README.md) for setup, supported behavior, data limitations, and the persistent indexer workflow.
