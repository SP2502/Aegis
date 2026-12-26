import {blockRuleID, buildBlockRule, parseDomains, parseSite} from "./blocklist.mjs";
import {desktopRuleCount, syncDesktop} from "./desktop-sync.mjs";
import {blockPageAccess, browserRulesLock, refreshBlockPages, updateSiteRules} from "./block-page-rules.mjs";

const api = globalThis.browser ?? globalThis.chrome;

const syncButton = document.querySelector("#desktop-sync");
const desktopStatus = document.querySelector("#desktop-status");
const desktopCount = document.querySelector("#desktop-count");
const desktopSummary = document.querySelector("#desktop-summary");
const customCount = document.querySelector("#custom-count");
const safesearchStatus = document.querySelector("#safesearch-status");
const rules = api.declarativeNetRequest;
const noticeButton = document.querySelector("#enable-block-page");
const noticeSummary = document.querySelector("#notice-summary");
const noticeStatus = document.querySelector("#notice-status");

function feedback(element, text, state = "") {
  element.textContent = text;
  element.dataset.state = state;
}

function showDesktopCount(count) {
  desktopCount.textContent = count;
  desktopSummary.textContent = count === 0
    ? "No desktop rules are active."
    : `${count} ${count === 1 ? "hostname is" : "hostnames are"} blocked by desktop rules.`;
}

function showBlockPageAccess(enabled) {
  noticeButton.hidden = enabled;
  noticeSummary.textContent = enabled
    ? "AEGIS blocked page is on."
    : "Enable the AEGIS message for blocked sites.";
}

navigator.locks.request(browserRulesLock, () => refreshBlockPages(api)).then(showBlockPageAccess).catch(() => {
  feedback(noticeStatus, "Could not check blocked page access.", "error");
});
noticeButton.addEventListener("click", async () => {
  noticeButton.disabled = true;
  try {
    if (!await api.permissions.request(blockPageAccess)) {
      feedback(noticeStatus, "Site access is required to show the AEGIS page. Chromium’s blocked message is still active.");
      return;
    }
    const enabled = await navigator.locks.request(browserRulesLock, () => refreshBlockPages(api));
    showBlockPageAccess(enabled);
    feedback(noticeStatus, enabled ? "Reload the blocked tab to see the AEGIS page." : "");
  } catch {
    feedback(noticeStatus, "Could not enable the AEGIS blocked page. Try again.", "error");
  } finally {
    noticeButton.disabled = false;
  }
});

rules.getEnabledRulesets().then(enabled => {
  const active = enabled.includes("safesearch");
  feedback(safesearchStatus, active ? "On" : "Off", active ? "on" : "");
}).catch(() => feedback(safesearchStatus, "Unavailable"));

syncButton.addEventListener("click", async () => {
  syncButton.disabled = true;
  syncButton.textContent = "Syncing…";
  feedback(desktopStatus, "Connecting to AEGIS Desktop.");
  try {
    const {datasetVersion, policyVersion, count} = await navigator.locks.request(
      browserRulesLock, () => syncDesktop(api),
    );
    showDesktopCount(count);
    feedback(desktopStatus, `Synced ${count} pilot domains from dataset ${datasetVersion} (policy ${policyVersion}).`);
  } catch {
    const saved = Number(desktopCount.textContent);
    const recovery = saved > 0 ? " The previous block list stays active." : "";
    feedback(desktopStatus, `Couldn’t sync. Check that AEGIS Desktop and its browser bridge are set up, then retry.${recovery}`, "error");
  } finally {
    syncButton.disabled = false;
    syncButton.textContent = "Sync from desktop";
  }
});

const quickForm = document.querySelector("#quick-block");
const site = document.querySelector("#site");
const quickButton = quickForm.querySelector("button");
const siteStatus = document.querySelector("#site-status");
const form = document.querySelector("#bulk-block");
const domains = document.querySelector("#domains");
const button = form.querySelector("button");
const status = document.querySelector("#status");
let savedText = "";

function customDomains(active) {
  return active.find(rule => rule.id === blockRuleID)?.condition.requestDomains ?? [];
}

async function replaceCustomDomains(list) {
  await updateSiteRules(api, [blockRuleID], list.length ? [buildBlockRule(list)] : []);
}

function showCustomDomains(list) {
  savedText = list.join("\n");
  domains.value = savedText;
  customCount.textContent = list.length;
}

try {
  const active = await rules.getDynamicRules();
  showCustomDomains(customDomains(active));
  showDesktopCount(desktopRuleCount(active));
  domains.disabled = false;
  site.disabled = false;
} catch {
  desktopSummary.textContent = "Could not read desktop rules.";
  feedback(status, "Could not load blocked domains. Reopen the sidebar to try again.", "error");
}

site.addEventListener("input", () => {
  quickButton.disabled = !site.value.trim();
  site.removeAttribute("aria-invalid");
  feedback(siteStatus, "");
});

quickForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (quickButton.disabled) return;
  let domain;
  try {
    domain = parseSite(site.value);
  } catch (error) {
    site.setAttribute("aria-invalid", "true");
    feedback(siteStatus, error.message, "error");
    site.focus();
    return;
  }
  if (domains.value !== savedText) {
    feedback(siteStatus, "Save your list edits before blocking another site.", "error");
    return;
  }
  quickButton.disabled = true;
  site.readOnly = true;
  domains.readOnly = true;
  try {
    await navigator.locks.request(browserRulesLock, async () => {
      const current = customDomains(await rules.getDynamicRules());
      if (current.some(blocked => domain === blocked || domain.endsWith("." + blocked))) {
        showCustomDomains(current);
        feedback(siteStatus, `${domain} is already covered by your block list.`);
        return;
      }
      if (current.length >= 200) {
        feedback(siteStatus, "Your list is full. Remove a domain to add another.", "error");
        return;
      }
      const updated = [...current, domain].sort();
      await replaceCustomDomains(updated);
      showCustomDomains(updated);
      site.value = "";
      feedback(siteStatus, `Blocked ${domain} in this profile. Reload any open pages on this site to apply the block.`);
    });
  } catch {
    feedback(siteStatus, "Could not block the site. Try again.", "error");
  } finally {
    domains.readOnly = false;
    site.readOnly = false;
    quickButton.disabled = !site.value.trim();
  }
});

domains.addEventListener("input", () => {
  button.disabled = domains.value === savedText;
  domains.removeAttribute("aria-invalid");
  feedback(status, button.disabled ? "" : "Unsaved changes.");
});

form.addEventListener("submit", async event => {
  event.preventDefault();
  if (button.disabled) return;
  button.disabled = true;
  const submitted = domains.value;
  let list;
  try {
    list = parseDomains(submitted);
  } catch (error) {
    domains.setAttribute("aria-invalid", "true");
    feedback(status, error.message, "error");
    domains.focus();
    button.disabled = false;
    return;
  }
  domains.disabled = true;
  quickButton.disabled = true;
  button.textContent = "Saving…";
  try {
    await navigator.locks.request(browserRulesLock, async () => {
      const current = customDomains(await rules.getDynamicRules());
      if (current.join("\n") !== savedText) {
        throw new Error("The list changed in another panel. Reopen this sidebar before editing.");
      }
      await replaceCustomDomains(list);
      showCustomDomains(list);
    });
    feedback(status, list.length ? `Saved ${list.length} blocked ${list.length === 1 ? "domain" : "domains"}.` : "Block list cleared.");
  } catch (error) {
    feedback(status, error.message.startsWith("The list changed")
      ? error.message : "Could not save blocked domains. Try again.", "error");
  } finally {
    domains.disabled = false;
    quickButton.disabled = !site.value.trim();
    button.disabled = domains.value === savedText;
    button.textContent = "Save blocked domains";
  }
});

domains.addEventListener("keydown", event => {
  if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
    event.preventDefault();
    if (!button.disabled) form.requestSubmit();
  }
});
