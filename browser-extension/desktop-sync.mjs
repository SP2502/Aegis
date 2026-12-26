import {updateSiteRules} from "./block-page-rules.mjs";

const scope = "PILOT_EXACT_HOSTS";
const firstRuleID = 2000;
const limit = 8;
const hostPattern = /^[a-z0-9-]+(?:\.[a-z0-9-]+)+$/;

export function desktopRuleCount(rules) {
  return rules.filter(rule => rule.id >= firstRuleID && rule.id < firstRuleID + limit).length;
}

export function desktopRules(snapshot) {
  if (!snapshot || snapshot.scope !== scope ||
      !Number.isSafeInteger(snapshot.dataset_version) || snapshot.dataset_version < 1 ||
      !Number.isSafeInteger(snapshot.policy_version) || snapshot.policy_version < 1 ||
      !Array.isArray(snapshot.domains) || snapshot.domains.length > limit ||
      snapshot.domains.some(domain => typeof domain !== "string" || domain.length > 253 || !hostPattern.test(domain))) {
    throw new Error("Invalid desktop snapshot.");
  }
  return [...new Set(snapshot.domains)].sort().map((domain, index) => ({
    id: firstRuleID + index,
    priority: 10,
    action: {type: "block"},
    condition: {
      regexFilter: `^https?://([^/?#@]*@)?${domain.replaceAll(".", "\\.")}\\.?([:/?#]|$)`,
      resourceTypes: ["main_frame", "sub_frame"],
    },
  }));
}

export async function syncDesktop(browser) {
  const response = await browser.runtime.sendNativeMessage("com.aegis.browser", {type: "getBlockSnapshot"});
  if (!response?.ok) throw new Error("The AEGIS desktop snapshot is unavailable.");
  const snapshot = response.snapshot;
  const rules = desktopRules(snapshot);
  await updateSiteRules(browser, Array.from({length: limit}, (_, index) => firstRuleID + index), rules);
  return {datasetVersion: snapshot.dataset_version, policyVersion: snapshot.policy_version, count: rules.length};
}
