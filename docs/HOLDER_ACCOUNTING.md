# Holder accounting

The Go indexer decodes the indexed sender and recipient from the final 20 bytes of Transfer topics 1 and 2, and interprets the 32-byte event data as an unsigned integer. It never converts canonical amounts to floating point.

- Mint: the zero address is excluded; the recipient balance increases.
- Burn: the sender balance decreases; the zero address is excluded.
- Ordinary transfer: sender decreases and recipient increases in the same range transaction.
- Self-transfer: event is retained, balances are unchanged.
- Zero-value transfer: event is retained, balances are unchanged.
- Duplicate log: the canonical unique key prevents a second balance application.
- Negative sender balance or total-supply mismatch: the range transaction is rejected and the checkpoint does not advance.

Balances and amounts use PostgreSQL `NUMERIC(78,0)`, sufficient for uint256 values. Rows at zero may remain in storage; positive holder counts must filter on `balance > 0`. The current scanner does not handle rebases, non-Transfer balance changes, or distributions that bypass ordinary transfers.
