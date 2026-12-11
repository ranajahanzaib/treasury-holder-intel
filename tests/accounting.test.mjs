import assert from "node:assert/strict";
import test from "node:test";
import {
  applyTransferLogs,
  positiveBalances,
  topShareBasisPoints,
  ZERO_ADDRESS,
} from "../apps/web/lib/accounting.mjs";

const address = (n) => `0x${n.toString(16).padStart(40, "0")}`;
const topic = (address) => `0x${address.slice(2).padStart(64, "0")}`;
let sequence = 0;
function transfer(from, to, amount, block = 1) {
  sequence++;
  return {
    blockHash: `0x${block.toString(16).padStart(64, "0")}`,
    transactionHash: `0x${sequence.toString(16).padStart(64, "0")}`,
    logIndex: "0x0",
    blockNumber: `0x${block.toString(16)}`,
    topics: ["0xddf252ad", topic(from), topic(to)],
    data: `0x${amount.toString(16)}`,
  };
}

test("mints and burns change holder balances while excluding the zero address", () => {
  const balances = new Map(),
    seen = new Set();
  applyTransferLogs(balances, seen, [
    transfer(ZERO_ADDRESS, address(1), 500n),
    transfer(address(1), ZERO_ADDRESS, 120n),
  ]);
  assert.deepEqual(positiveBalances(balances), [
    { address: address(1), balance: 380n },
  ]);
  assert.equal(balances.has(ZERO_ADDRESS), false);
});

test("self-transfers and zero-value transfers preserve supply", () => {
  const balances = new Map([[address(1), 75n]]),
    seen = new Set();
  applyTransferLogs(balances, seen, [
    transfer(address(1), address(1), 25n),
    transfer(address(1), address(2), 0n),
  ]);
  assert.equal(balances.get(address(1)), 75n);
  assert.equal(balances.get(address(2)), 0n);
});

test("duplicate canonical event identity is applied once", () => {
  const balances = new Map(),
    seen = new Set();
  const log = transfer(ZERO_ADDRESS, address(3), 90n);
  assert.equal(applyTransferLogs(balances, seen, [log, log]), 1);
  assert.equal(balances.get(address(3)), 90n);
});

test("negative balances stop an incomplete or incorrect replay", () => {
  assert.throws(
    () =>
      applyTransferLogs(new Map(), new Set(), [
        transfer(address(4), address(5), 1n, 22),
      ]),
    /Negative reconstructed balance at block 22/,
  );
});

test("ordinary transfers conserve supply and top-N concentration uses integers", () => {
  const balances = new Map(),
    seen = new Set();
  const logs = [
    transfer(ZERO_ADDRESS, address(1), 800n),
    transfer(ZERO_ADDRESS, address(2), 200n),
    transfer(address(1), address(2), 100n),
  ];
  applyTransferLogs(balances, seen, logs);
  assert.equal(
    positiveBalances(balances).reduce((sum, h) => sum + h.balance, 0n),
    1000n,
  );
  assert.equal(topShareBasisPoints(balances, 1000n, 1), 7000n);
  assert.equal(topShareBasisPoints(balances, 1000n, 10), 10000n);
});

test("missing or zero supply does not imply positive concentration", () => {
  assert.equal(topShareBasisPoints(new Map([[address(1), 500n]]), 0n), 0n);
});
