"use client";

import { useMemo, useState } from "react";
import {
  applyTransferLogs,
  positiveBalances,
  topShareBasisPoints,
} from "../lib/accounting.mjs";

type Holder = { address: string; balance: bigint };
type Result = {
  chainId: string;
  block: string;
  blockHash: string;
  decimals: number;
  supply: bigint;
  holders: Holder[];
  logs: number;
  fromBlock: string;
};
const TRANSFER_TOPIC =
  "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef";
const short = (v: string) => `${v.slice(0, 6)}…${v.slice(-4)}`;
const fmt = (n: number, digits = 1) =>
  new Intl.NumberFormat("en-US", { maximumFractionDigits: digits }).format(n);
const fmtUnits = (v: bigint, d: number) => {
  const base = 10n ** BigInt(d);
  const whole = v / base;
  const frac = (v % base).toString().padStart(d, "0").slice(0, 2);
  return `${new Intl.NumberFormat("en-US").format(whole)}${d ? `.${frac}` : ""}`;
};
async function rpc(url: string, method: string, params: unknown[]) {
  const res = await fetch(url, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }),
  });
  if (!res.ok) throw new Error(`RPC returned HTTP ${res.status}`);
  const json = await res.json();
  if (json.error) throw new Error(json.error.message || "RPC request failed");
  return json.result;
}

export default function Home() {
  const [nav, setNav] = useState("Overview");
  const [rpcUrl, setRpcUrl] = useState("");
  const [address, setAddress] = useState("");
  const [fromBlock, setFromBlock] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [query, setQuery] = useState("");
  const [drawer, setDrawer] = useState(false);
  const filtered = useMemo(
    () =>
      result?.holders.filter((h) => h.address.includes(query.toLowerCase())) ??
      [],
    [result, query],
  );
  const total = result?.holders.length ?? 0;
  const conc = result
    ? Number(
        topShareBasisPoints(
          new Map(result.holders.map((h) => [h.address, h.balance])),
          result.supply,
        ),
      ) / 100
    : 0;
  function navigate(item: string) {
    setNav(item);
    if (
      item === "Evidence library" ||
      item === "Contract controls" ||
      item === "Yield monitor"
    ) {
      setDrawer(true);
      return;
    }
    const target =
      item === "Funds"
        ? "fund-verification"
        : item === "Compare" || item === "Holder intelligence"
          ? "analytics"
          : item === "Exit workbench"
            ? "scan-workbench"
            : "overview";
    document
      .getElementById(target)
      ?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  async function scan() {
    setError("");
    setResult(null);
    if (!/^https?:\/\//i.test(rpcUrl))
      return setError(
        "Enter an HTTP(S) Ethereum JSON-RPC endpoint. Your provider URL stays in this browser.",
      );
    if (!/^0x[a-fA-F0-9]{40}$/.test(address))
      return setError("Enter a valid 20-byte token contract address.");
    if (!/^\d+$/.test(fromBlock))
      return setError(
        "Enter the deployment block number to ensure the reconstruction starts at the beginning.",
      );
    setBusy(true);
    try {
      const [chainHex, finalized, decimalsHex] = await Promise.all([
        rpc(rpcUrl, "eth_chainId", []),
        rpc(rpcUrl, "eth_getBlockByNumber", ["finalized", false]),
        rpc(rpcUrl, "eth_call", [
          { to: address, data: "0x313ce567" },
          "finalized",
        ]),
      ]);
      if (BigInt(chainHex) !== 1n)
        throw new Error(
          `This initial release scans Ethereum mainnet only; RPC returned chain ID ${BigInt(chainHex)}.`,
        );
      if (!finalized?.number)
        throw new Error(
          "Provider did not return a finalized block. No data was published.",
        );
      const tip = BigInt(finalized.number);
      const start = BigInt(fromBlock);
      if (start > tip)
        throw new Error(
          "Deployment block is newer than the finalized chain head.",
        );
      const decimals = Number(BigInt(decimalsHex));
      if (!Number.isInteger(decimals) || decimals > 36)
        throw new Error("Token decimals() returned an unsupported value.");
      const balances = new Map<string, bigint>();
      const seenLogs = new Set<string>();
      let cursor = start;
      let logCount = 0;
      let step = 5000n;
      while (cursor <= tip) {
        const end = cursor + step - 1n > tip ? tip : cursor + step - 1n;
        let logs: Array<{
          address: string;
          blockHash: string;
          blockNumber: string;
          transactionHash: string;
          logIndex: string;
          topics: string[];
          data: string;
        }>;
        try {
          logs = await rpc(rpcUrl, "eth_getLogs", [
            {
              address,
              fromBlock: `0x${cursor.toString(16)}`,
              toBlock: `0x${end.toString(16)}`,
              topics: [TRANSFER_TOPIC],
            },
          ]);
        } catch (e) {
          if (step > 1n) {
            step = step / 2n;
            continue;
          }
          throw e;
        }
        logs.sort((a, b) =>
          BigInt(a.blockNumber) === BigInt(b.blockNumber)
            ? BigInt(a.logIndex) < BigInt(b.logIndex)
              ? -1
              : 1
            : BigInt(a.blockNumber) < BigInt(b.blockNumber)
              ? -1
              : 1,
        );
        logCount += applyTransferLogs(balances, seenLogs, logs);
        cursor = end + 1n;
      }
      const supplyHex = await rpc(rpcUrl, "eth_call", [
        { to: address, data: "0x18160ddd" },
        finalized.number,
      ]);
      const supply = BigInt(supplyHex);
      const canonicalTip = await rpc(rpcUrl, "eth_getBlockByNumber", [
        finalized.number,
        false,
      ]);
      if (canonicalTip?.hash?.toLowerCase() !== finalized.hash.toLowerCase())
        throw new Error(
          "The provider’s finalized block hash changed during indexing. Discarding this scan; run it again against a consistent provider.",
        );
      const holders = positiveBalances(balances).sort((a, b) =>
        a.balance === b.balance ? 0 : a.balance > b.balance ? -1 : 1,
      );
      const reconstructed = holders.reduce((s, h) => s + h.balance, 0n);
      if (reconstructed !== supply)
        throw new Error(
          `Supply reconciliation failed at finalized block ${BigInt(finalized.number)}. Indexed balances ${fmtUnits(reconstructed, decimals)}; on-chain totalSupply ${fmtUnits(supply, decimals)}. Snapshot withheld.`,
        );
      setResult({
        chainId: BigInt(chainHex).toString(),
        block: BigInt(finalized.number).toString(),
        blockHash: finalized.hash,
        decimals,
        supply,
        holders,
        logs: logCount,
        fromBlock,
      });
    } catch (e) {
      setError(
        e instanceof Error
          ? e.message
          : "Indexing failed. Check the endpoint, address, and deployment block.",
      );
    } finally {
      setBusy(false);
    }
  }
  function exportCsv() {
    if (!result) return;
    const rows = [
      ["address", "raw_balance", "formatted_balance"],
      ...result.holders.map((h) => [
        h.address,
        h.balance.toString(),
        fmtUnits(h.balance, result.decimals),
      ]),
    ];
    const csv = rows.map((row) => row.join(",")).join("\n");
    const url = URL.createObjectURL(new Blob([csv], { type: "text/csv" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `treasurylens-holders-${result.block}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <main className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="#overview" aria-label="TreasuryLens home">
          <span className="brand-mark">T</span>
          <span>
            <b>TreasuryLens</b>
            <small>INDEPENDENT VERIFICATION</small>
          </span>
        </a>
        <div className="workspace">
          <span className="workspace-dot" /> Ethereum mainnet{" "}
          <span className="chevron">⌄</span>
        </div>
        <p className="nav-label">WORKSPACE</p>
        <nav aria-label="Primary navigation">
          {["Overview", "Funds", "Compare", "Evidence library"].map(
            (item, i) => (
              <button
                key={item}
                className={`nav-item ${nav === item ? "selected" : ""}`}
                onClick={() => navigate(item)}
              >
                <span className="nav-icon">{["◫", "◈", "⇄", "▤"][i]}</span>
                {item}
                {item === "Funds" && (
                  <span className="nav-count">{result ? 1 : 0}</span>
                )}
              </button>
            ),
          )}
        </nav>
        <p className="nav-label second">ANALYSIS</p>
        <nav aria-label="Analysis navigation">
          {[
            "Holder intelligence",
            "Exit workbench",
            "Contract controls",
            "Yield monitor",
          ].map((item, i) => (
            <button
              key={item}
              className={`nav-item ${nav === item ? "selected" : ""}`}
              onClick={() => navigate(item)}
            >
              <span className="nav-icon">{["◎", "↗", "⌘", "⌁"][i]}</span>
              {item}
            </button>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="help-card">
            <span className="help-icon">✳</span>
            <b>Evidence over assumptions</b>
            <p>
              Every finding links back to its source. Unknown means unknown.
            </p>
            <button onClick={() => setDrawer(true)}>
              Our methodology <span>↗</span>
            </button>
          </div>
          <button className="nav-item" onClick={() => setDrawer(true)}>
            <span className="nav-icon">⚙</span>Settings & data sources
          </button>
          <div className="user-row">
            <div className="avatar">TL</div>
            <div>
              <b>Research workspace</b>
              <small>Read-only access</small>
            </div>
            <span className="more">···</span>
          </div>
        </div>
      </aside>
      <section className="main-area">
        <header className="topbar">
          <div className="crumb">
            Workspace <span>/</span> <b>{nav}</b>
          </div>
          <div className="top-actions">
            <button
              className="search-trigger"
              onClick={() => document.getElementById("token-address")?.focus()}
            >
              <span>⌕</span> Search funds, addresses… <kbd>⌘ K</kbd>
            </button>
            <button
              className="icon-button"
              aria-label="Open evidence information"
              onClick={() => setDrawer(true)}
            >
              ⓘ
            </button>
            <button
              className="avatar small-avatar"
              aria-label="Research workspace"
            >
              TL
            </button>
          </div>
        </header>
        <div className="content" id="overview">
          <div className="page-heading">
            <div>
              <div className="eyebrow">
                <span className="live-dot" /> INDEPENDENT ON-CHAIN INTELLIGENCE
              </div>
              <h1>{nav === "Overview" ? "Market overview" : nav}</h1>
              <p>Know what the chain proves. See what remains unknown.</p>
            </div>
            <div className="head-right">
              <div className={`data-badge ${result ? "verified" : "pending"}`}>
                <span className="status-dot" />
                {result ? "RECONCILED SNAPSHOT" : "NO VERIFIED SNAPSHOT"}
              </div>
              <button
                className="outline-button"
                onClick={() => setDrawer(true)}
              >
                ◷{" "}
                <span>
                  {result
                    ? `Block ${Number(result.block).toLocaleString()}`
                    : "Snapshot details"}
                </span>
                ⌄
              </button>
            </div>
          </div>
          {!result && (
            <div className="notice">
              <span className="notice-icon">i</span>
              <div>
                <b>Registry verification is in progress</b>
                <p>
                  No fund deployments are currently configured as independently
                  verified. Add a token contract below to reconstruct balances
                  directly from Ethereum. No market figures are shown until the
                  indexed history reconciles with on-chain supply.
                </p>
              </div>
              <button
                aria-label="More about this notice"
                onClick={() => setDrawer(true)}
              >
                ↗
              </button>
            </div>
          )}
          <div className="section-title-row">
            <div>
              <h2>Ethereum fund universe</h2>
              <p>Live contract reads · finalized block data</p>
            </div>
            <button className="quiet-button" onClick={() => setDrawer(true)}>
              Registry methodology <span>↗</span>
            </button>
          </div>
          <div className="metric-grid">
            <Metric
              label="Indexed token contracts"
              value={result ? "1" : "—"}
              sub={
                result
                  ? "Ad hoc scan · fund status unknown"
                  : "No reviewed addresses"
              }
              icon="◈"
            />
            <Metric
              label="Outstanding value"
              value="Not available"
              sub="NAV is not assumed to be $1"
              icon="$"
            />
            <Metric
              label="Active holders (7d)"
              value="Not available"
              sub="Requires a dated snapshot series"
              icon="◎"
            />
            <Metric
              label="Top 10 concentration"
              value={result ? `${fmt(conc, 2)}%` : "Not available"}
              sub={
                result
                  ? "Raw address concentration"
                  : "No reconciled holder snapshot"
              }
              icon="◉"
            />
          </div>
          {result ? (
            <div className="metrics-foot">
              <span className="checkmark">✓</span> Supply reconciled at
              finalized block <b>{Number(result.block).toLocaleString()}</b> ·{" "}
              {result.logs.toLocaleString()} transfer logs from block{" "}
              {Number(result.fromBlock).toLocaleString()} · chain ID{" "}
              {result.chainId}
            </div>
          ) : (
            <div className="metrics-foot muted">
              <span>ⓘ</span> Illustrative layouts are not used as market
              observations. No funds, yields, activity, or liquidity have been
              inferred.
            </div>
          )}
          <div className="charts-grid" id="analytics">
            <section className="panel concentration-panel">
              <div className="panel-head">
                <div>
                  <h3>Concentration & activity</h3>
                  <p>Ownership concentration versus holder participation</p>
                </div>
                <button
                  className="dots"
                  onClick={() => setDrawer(true)}
                  aria-label="Chart methodology"
                >
                  ···
                </button>
              </div>
              {result ? (
                <div className="chart-empty-active">
                  <div className="chart-kpi">
                    <b>{fmt(conc, 2)}%</b>
                    <span>Top 10 share of supply</span>
                  </div>
                  <div
                    className="mini-bars"
                    aria-label="Balance rank distribution"
                  >
                    {result.holders.slice(0, 12).map((h) => (
                      <i
                        key={h.address}
                        style={{
                          height: `${Math.max(8, Number((h.balance * 100n) / (result.holders[0]?.balance || 1n)))}%`,
                        }}
                        title={`${short(h.address)} · ${fmtUnits(h.balance, result.decimals)}`}
                      />
                    ))}
                  </div>
                  <p className="chart-foot">
                    Ranked balances · {total.toLocaleString()} current
                    addresses. Activity windows require indexed daily history.
                  </p>
                </div>
              ) : (
                <div className="chart-empty">
                  <div className="empty-chart-icon">⌁</div>
                  <b>Waiting for verified observations</b>
                  <span>
                    Concentration requires a complete holder reconstruction.
                    Activity requires a dated series.
                  </span>
                  <div className="axis-labels">
                    <span>LOW CONCENTRATION</span>
                    <span>HIGH CONCENTRATION</span>
                  </div>
                </div>
              )}
            </section>
            <section className="panel activity-panel">
              <div className="panel-head">
                <div>
                  <h3>Holder activity</h3>
                  <p>Unique current holders active in the last 7 days</p>
                </div>
                <button
                  className="period-button"
                  onClick={() => setDrawer(true)}
                >
                  7 days⌄
                </button>
              </div>
              <div className="activity-visual">
                <div className="activity-value">
                  —<small> addresses</small>
                </div>
                <div className="activity-note">
                  <span>◌</span> A single block scan cannot establish a
                  seven-day activity window.
                </div>
              </div>
              <div className="activity-bottom">
                <div>
                  <small>30-DAY ACTIVE</small>
                  <b>Unavailable</b>
                </div>
                <div>
                  <small>TRANSFER VOLUME</small>
                  <b>Unavailable</b>
                </div>
                <div>
                  <small>FRESHNESS</small>
                  <b>{result ? "Current scan" : "Not indexed"}</b>
                </div>
              </div>
            </section>
          </div>
          <div className="section-title-row table-title" id="fund-verification">
            <div>
              <h2>Fund verification</h2>
              <p>Evidence status across reviewed Ethereum deployments</p>
            </div>
            <button className="quiet-button" onClick={() => setDrawer(true)}>
              View all findings <span>↗</span>
            </button>
          </div>
          <section className="panel table-panel">
            <div className="table-toolbar">
              <div className="table-status">
                <span className="status-dot amber" />
                {result
                  ? "1 ad-hoc contract scan"
                  : "Registry awaiting reviewed deployments"}
              </div>
              <label className="table-search">
                <span>⌕</span>
                <input
                  aria-label="Filter by address"
                  placeholder="Filter contracts…"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
              </label>
              <button
                className="outline-button compact"
                onClick={exportCsv}
                disabled={!result}
              >
                ⇩ <span>Export CSV</span>
              </button>
            </div>
            {result ? (
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>CONTRACT / HOLDER</th>
                      <th>TYPE</th>
                      <th>RECONSTRUCTED BALANCE</th>
                      <th>VERIFICATION</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr className="fund-row">
                      <td>
                        <div className="fund-name">
                          <span className="fund-icon">◈</span>
                          <div>
                            <b>Unclassified ERC-20</b>
                            <small>{short(address)} · Ethereum mainnet</small>
                          </div>
                        </div>
                      </td>
                      <td>
                        <span className="type-pill">TOKEN</span>
                      </td>
                      <td>
                        <b>{fmtUnits(result.supply, result.decimals)}</b>
                        <small className="under-cell">
                          Total supply · token units
                        </small>
                      </td>
                      <td>
                        <span className="verified-tag">
                          ✓ SUPPLY RECONCILED
                        </span>
                      </td>
                      <td>
                        <button
                          className="row-open"
                          onClick={() => setDrawer(true)}
                          aria-label="Open contract evidence"
                        >
                          ↗
                        </button>
                      </td>
                    </tr>
                    {filtered.slice(0, 8).map((h) => (
                      <tr key={h.address}>
                        <td className="address-cell">{h.address}</td>
                        <td>
                          <span className="type-pill">ADDRESS</span>
                        </td>
                        <td>
                          <b>{fmtUnits(h.balance, result.decimals)}</b>
                        </td>
                        <td>
                          <span className="neutral-tag">UNCLASSIFIED</span>
                        </td>
                        <td>
                          <button
                            className="row-open"
                            aria-label={`Inspect ${h.address}`}
                            onClick={() => setDrawer(true)}
                          >
                            ↗
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <div className="table-empty">
                <div className="empty-icon">◫</div>
                <b>No verified funds in the registry yet</b>
                <span>
                  Run a read-only scan for a specific token contract to inspect
                  balances.
                </span>
              </div>
            )}
            <div className="table-footer">
              <span>
                {result
                  ? `${total.toLocaleString()} positive-balance addresses · logs are replayed in block order`
                  : "Registry records will appear after source and deployment review"}
              </span>
              <span>
                {result
                  ? `Block hash ${short(result.blockHash)}`
                  : "Evidence standard ↗"}
              </span>
            </div>
          </section>
          <section className="connect-section" id="scan-workbench">
            <div className="connect-copy">
              <div className="eyebrow">READ-ONLY RPC SCAN</div>
              <h2>Verify a token directly</h2>
              <p>
                Provide a public or self-hosted Ethereum JSON-RPC endpoint and
                the contract’s deployment block. TreasuryLens fetches finalized
                Transfer logs, reconstructs address balances with integer
                arithmetic, then reconciles the result against{" "}
                <code>totalSupply()</code>. Values stay in this browser session.
              </p>
              <div className="scan-notes">
                <span>✓ No wallet connection</span>
                <span>✓ No transaction signing</span>
                <span>✓ Supply mismatch blocks results</span>
              </div>
            </div>
            <form
              className="scan-form"
              onSubmit={(e) => {
                e.preventDefault();
                void scan();
              }}
            >
              <label>
                JSON-RPC endpoint
                <input
                  value={rpcUrl}
                  onChange={(e) => setRpcUrl(e.target.value)}
                  placeholder="https://…"
                  type="url"
                  autoComplete="url"
                />
              </label>
              <label>
                Token contract address
                <input
                  id="token-address"
                  value={address}
                  onChange={(e) => setAddress(e.target.value)}
                  placeholder="0x…"
                  spellCheck={false}
                />
              </label>
              <label>
                Deployment block
                <input
                  value={fromBlock}
                  onChange={(e) => setFromBlock(e.target.value)}
                  placeholder="e.g. 18000000"
                  inputMode="numeric"
                />
              </label>
              {error && (
                <div className="error-message" role="alert">
                  {error}
                </div>
              )}
              <button className="primary-button" disabled={busy}>
                {busy ? (
                  <>
                    <span className="spinner" /> Scanning finalized history…
                  </>
                ) : (
                  <>
                    Run read-only scan <span>→</span>
                  </>
                )}
              </button>
              <small className="form-foot">
                Large backfills depend on provider history and rate limits. An
                incomplete or unreconciled scan is never presented as verified.
              </small>
            </form>
          </section>
          <footer className="footer">
            <span>
              © 2026 TreasuryLens · Independent verification for tokenized
              Treasury markets
            </span>
            <button onClick={() => setDrawer(true)}>Methodology</button>
            <button onClick={() => setDrawer(true)}>Data sources</button>
            <span className="footer-right">
              READ ONLY · NO FINANCIAL ADVICE
            </span>
          </footer>
        </div>
      </section>
      {drawer && (
        <div
          className="drawer-scrim"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setDrawer(false);
          }}
        >
          <aside
            className="evidence-drawer"
            role="dialog"
            aria-modal="true"
            aria-labelledby="drawer-title"
          >
            <div className="drawer-head">
              <span className="eyebrow">METHODOLOGY & EVIDENCE</span>
              <button
                className="icon-button"
                onClick={() => setDrawer(false)}
                aria-label="Close evidence panel"
              >
                ×
              </button>
            </div>
            <h2 id="drawer-title">What the chain can prove</h2>
            <p>
              TreasuryLens separates finalized blockchain observations,
              deterministic calculations, issuer disclosures, and unavailable
              evidence.
            </p>
            <div className="evidence-item">
              <span className="evidence-icon teal">◈</span>
              <div>
                <b>Direct chain observation</b>
                <p>
                  Transfer logs and contract calls are queried from the RPC
                  endpoint you provide. Snapshot block hash and chain ID are
                  retained with the scan.
                </p>
              </div>
            </div>
            <div className="evidence-item">
              <span className="evidence-icon blue">∑</span>
              <div>
                <b>Deterministically derived</b>
                <p>
                  Balances replay Transfer events in block and log order using
                  arbitrary precision integers. The sum of positive balances
                  must equal on-chain totalSupply.
                </p>
              </div>
            </div>
            <div className="evidence-item">
              <span className="evidence-icon amber">!</span>
              <div>
                <b>Scope limitations</b>
                <p>
                  Transfer replay does not cover rebases, nonstandard balance
                  changes, beneficial ownership, permission controls, off-chain
                  redemptions, NAV, or historical daily activity.
                </p>
              </div>
            </div>
            <div className="evidence-item">
              <span className="evidence-icon muted-icon">?</span>
              <div>
                <b>Unknown stays unknown</b>
                <p>
                  A successful transfer does not establish open transferability
                  or an available redemption route. Missing queue data is never
                  reported as zero.
                </p>
              </div>
            </div>
            <div className="drawer-source">
              <b>Protocol references</b>
              <a
                href="https://ethereum.org/developers/docs/apis/json-rpc/"
                target="_blank"
                rel="noreferrer"
              >
                Ethereum JSON-RPC documentation ↗
              </a>
              <a
                href="https://eips.ethereum.org/EIPS/eip-20"
                target="_blank"
                rel="noreferrer"
              >
                ERC-20 standard ↗
              </a>
              <a
                href="https://home.treasury.gov/resource-center/data-chart-center/interest-rates"
                target="_blank"
                rel="noreferrer"
              >
                U.S. Treasury interest rates ↗
              </a>
            </div>
          </aside>
        </div>
      )}
    </main>
  );
}

function Metric({
  label,
  value,
  sub,
  icon,
}: {
  label: string;
  value: string;
  sub: string;
  icon: string;
}) {
  return (
    <article className="metric-card">
      <div className="metric-top">
        <span>{label}</span>
        <span className="metric-icon">{icon}</span>
      </div>
      <div
        className={`metric-value ${value === "Not available" ? "unavailable" : ""}`}
      >
        {value}
      </div>
      <div className="metric-sub">
        <span className="metric-dot" />
        {sub}
      </div>
    </article>
  );
}
