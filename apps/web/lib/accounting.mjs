export const ZERO_ADDRESS = "0x0000000000000000000000000000000000000000";

/**
 * Replay ERC-20 Transfer logs into address balances with uint256 precision.
 * Logs must be from one token and supplied in block/log-index order.
 * @param {Map<string, bigint>} balances
 * @param {Set<string>} seen
 * @param {Array<{blockHash: string, transactionHash: string, logIndex: string, blockNumber: string, topics: string[], data: string}>} logs
 * @returns {number} Number of unique logs applied.
 */
export function applyTransferLogs(balances, seen, logs) {
  let applied = 0;
  for (const log of logs) {
    if (log.topics.length < 3) continue;
    const id = `${log.blockHash.toLowerCase()}:${log.transactionHash.toLowerCase()}:${BigInt(log.logIndex)}`;
    if (seen.has(id)) continue;
    const from = `0x${log.topics[1].slice(-40).toLowerCase()}`;
    const to = `0x${log.topics[2].slice(-40).toLowerCase()}`;
    const amount = BigInt(log.data || "0x0");
    if (amount < 0n) throw new Error("Transfer value must be unsigned");
    if (from !== ZERO_ADDRESS) {
      const next = (balances.get(from) ?? 0n) - amount;
      if (next < 0n)
        throw new Error(
          `Negative reconstructed balance at block ${BigInt(log.blockNumber)}`,
        );
      balances.set(from, next);
    }
    if (to !== ZERO_ADDRESS)
      balances.set(to, (balances.get(to) ?? 0n) + amount);
    seen.add(id);
    applied++;
  }
  return applied;
}

/** @param {Map<string, bigint>} balances */
export function positiveBalances(balances) {
  return [...balances]
    .filter(([, amount]) => amount > 0n)
    .map(([address, balance]) => ({ address, balance }));
}

/** @param {Map<string, bigint>} balances @param {bigint} supply @param {number} count */
export function topShareBasisPoints(balances, supply, count = 10) {
  if (supply <= 0n) return 0n;
  const top = positiveBalances(balances)
    .sort((a, b) =>
      a.balance === b.balance ? 0 : a.balance > b.balance ? -1 : 1,
    )
    .slice(0, count);
  return (
    (top.reduce((sum, holder) => sum + holder.balance, 0n) * 10000n) / supply
  );
}
