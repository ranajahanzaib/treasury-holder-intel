# Fund registry

Each JSON file is a version-controlled candidate record. `in_review` records may contain issuer-published contract identities before deployment history, proxy authority, and capabilities have been independently established. They must not be used to publish rankings or claims.

To promote an entry to `verified`, cite issuer or legal documents and direct on-chain evidence for each deployment, establish the deployment block, and mark that deployment's evidence status `verified`. Conflicting sources must remain visible and keep the entry in review. Null means unknown; it must never be treated as zero or inferred from another deployment.

Run `pnpm registry:check` to validate registry IDs, URLs, addresses, duplicate deployments, and promotion requirements. `config/schemas/fund-registry.schema.json` describes the entry shape for external tooling.
