# Evidence model

Every published finding should distinguish the source observation from any calculation or interpretation built on it. Missing evidence is `unknown`, never an implicit zero or a negative finding.

## Evidence record

A source record should retain:

- Source category: issuer or legal document, on-chain observation, independent reference, or derived calculation.
- Canonical source URL or chain and contract identity.
- Retrieval or observation timestamp in UTC.
- Snapshot block number and hash for chain data.
- Exact claim supported by the source, with a location such as page, section, method, or event identity.
- Raw response or immutable content hash where practical.
- Parser, calculation, and methodology version for derived observations.
- Review status and any known conflict with other evidence.

## Evidence categories

- **Observed:** directly returned by a specified chain or document source at a recorded time.
- **Derived:** reproducible calculation from identified inputs and versioned methodology.
- **Issuer-reported:** a statement or disclosure made by the product issuer; it is not an independent on-chain fact.
- **Inferred:** an interpretation supported by observations but not directly established by them. State the reasoning and uncertainty.
- **Unknown:** evidence is unavailable, incomplete, or conflicting. Do not render this as zero, false, or verified.

## Verification

A fund deployment is verified only after its legal product identity and chain address are supported by primary issuer or legal sources, the address and deployment history are independently checked on-chain, and material conflicts are resolved or clearly disclosed. Contract controls, proxy authority, redemption routes, NAV, and yield each require their own evidence; verifying the token address does not verify those capabilities.

Registry candidates follow the process in [`config/funds/README.md`](../config/funds/README.md). A registry status must not be interpreted as evidence for claims outside the scope that was reviewed.
