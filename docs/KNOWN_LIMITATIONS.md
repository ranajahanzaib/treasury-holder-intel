# Known limitations

- There are no verified fund deployment records in the repository. BENJI is an issuer-documented candidate under review. No candidate, including BENJI, should be presented as a verified fund until its legal structure and on-chain deployment evidence are reviewed. No observations should be attributed to BUIDL, OUSG, USTB, USYC, WTGXX, or USDY without the same review.
- The live dashboard currently displays an empty registry and unavailable metrics. It does not contain bundled synthetic market data.
- The Go service indexes one user-specified Ethereum mainnet contract at a time. It handles only standard ERC-20 Transfer accounting and requires a historical `totalSupply()` read for each range.
- The browser scan is not persistent and is limited to the current tab session.
- Daily holder/activity/concentration snapshots and beneficial-owner attribution are not implemented.
- Contract permission, proxy authority, issuer redemption, redemption queue, secondary venue, NAV, distribution, and yield adapters are not implemented.
- The public Workers API, D1/R2 publication, signed manifests, document ingestion, PDF/Parquet reports, and scheduled daily pipeline are not implemented.
- Responsive layouts have not been independently audited against WCAG 2.2 AA.
- Integration coverage does not yet include an actual RPC historical backfill, provider failover, PostgreSQL reorganization replay, Cloudflare publication, or browser automation.
