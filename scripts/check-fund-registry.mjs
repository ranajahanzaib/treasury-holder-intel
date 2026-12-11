import { readdir, readFile } from "node:fs/promises";
import { resolve } from "node:path";

const directory = resolve("config/funds");
const files = (await readdir(directory))
  .filter((name) => name.endsWith(".json"))
  .sort();
if (files.length === 0) throw new Error("config/funds has no registry entries");
const ids = new Set();
const deployments = new Set();
const addressPattern = /^0x[a-fA-F0-9]{40}$/;
const statuses = new Set(["in_review", "verified", "rejected"]);
const evidenceStatuses = new Set([
  "unverified",
  "conflicting",
  "reviewed",
  "verified",
]);

for (const file of files) {
  const entry = JSON.parse(await readFile(resolve(directory, file), "utf8"));
  const fail = (message) => {
    throw new Error(`${file}: ${message}`);
  };
  if (!/^[a-z0-9][a-z0-9-]*$/.test(entry.id ?? "")) fail("invalid id");
  if (ids.has(entry.id)) fail(`duplicate fund id ${entry.id}`);
  ids.add(entry.id);
  if (typeof entry.product_name !== "string" || !entry.product_name.trim())
    fail("product_name is required");
  if (!statuses.has(entry.verification_status))
    fail("invalid verification_status");
  if (!Array.isArray(entry.evidence) || entry.evidence.length === 0)
    fail("at least one evidence record is required");
  for (const item of entry.evidence) {
    try {
      new URL(item.url);
    } catch {
      fail(`invalid evidence URL: ${item.url}`);
    }
    if (!item.supports || !Number.isFinite(Date.parse(item.checked_at)))
      fail("evidence requires supports and checked_at");
  }
  if (!Array.isArray(entry.deployments)) fail("deployments must be an array");
  for (const deployment of entry.deployments) {
    if (!Number.isInteger(deployment.chain_id) || deployment.chain_id < 1)
      fail("invalid chain_id");
    if (!addressPattern.test(deployment.address ?? ""))
      fail(`invalid contract address: ${deployment.address}`);
    const key = `${deployment.chain_id}:${deployment.address.toLowerCase()}`;
    if (deployments.has(key)) fail(`duplicate deployment ${key}`);
    deployments.add(key);
    if (!evidenceStatuses.has(deployment.evidence_status))
      fail(`invalid evidence_status for ${key}`);
    if (
      entry.verification_status === "verified" &&
      (deployment.deployment_block == null ||
        deployment.evidence_status !== "verified")
    ) {
      fail(`verified fund has unverified deployment evidence: ${key}`);
    }
  }
}
console.log(
  `Validated ${files.length} registry entr${files.length === 1 ? "y" : "ies"} (${deployments.size} deployments).`,
);
