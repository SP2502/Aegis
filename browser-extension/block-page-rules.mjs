import {blockRuleID} from "./blocklist.mjs";

export const browserRulesLock = "aegis-browser-rules";
export const blockPageAccess = {origins: ["http://*/*", "https://*/*"]};
const offset = 3000;

function isSiteBlock(rule) {
  return rule.action.type === "block" && (rule.id === blockRuleID || (rule.id >= 2000 && rule.id < 2008));
}

function noticeRule(rule) {
  return {
    id: rule.id + offset,
    priority: rule.priority + 1,
    action: {type: "redirect", redirect: {extensionPath: "/blocked.html"}},
    condition: {...rule.condition, resourceTypes: ["main_frame"]},
  };
}

export async function updateSiteRules(browser, removeRuleIds, addRules) {
  const showNotice = await browser.permissions.contains(blockPageAccess);
  await browser.declarativeNetRequest.updateDynamicRules({
    removeRuleIds: removeRuleIds.flatMap(id => [id, id + offset]),
    addRules: showNotice ? [...addRules, ...addRules.filter(isSiteBlock).map(noticeRule)] : addRules,
  });
}

export async function refreshBlockPages(browser) {
  const current = await browser.declarativeNetRequest.getDynamicRules();
  const enabled = await browser.permissions.contains(blockPageAccess);
  const notices = current.filter(rule => rule.id === blockRuleID + offset || (rule.id >= 2000 + offset && rule.id < 2008 + offset));
  await browser.declarativeNetRequest.updateDynamicRules({
    removeRuleIds: notices.map(rule => rule.id),
    addRules: enabled ? current.filter(isSiteBlock).map(noticeRule) : [],
  });
  return enabled;
}
