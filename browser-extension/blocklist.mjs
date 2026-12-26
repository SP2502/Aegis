export const blockRuleID = 1000;

export function parseSite(input) {
  const text = input.trim();
  if (!text) throw new Error("Enter a website address.");
  let host;
  try {
    if (/^https?:\/\//i.test(text)) {
      const url = new URL(text);
      if (url.username || url.password) throw new Error("Credentials in URL");
      host = url.hostname;
    } else {
      host = text;
    }
    if (/\s/.test(host)) throw new Error("Whitespace in domain");
    const [domain] = parseDomains(host);
    if (domain) return domain;
  } catch {
    // Report the accepted input formats without repeating a pasted URL.
  }
  throw new Error("Enter a domain or an HTTP or HTTPS address.");
}

export function parseDomains(text) {
  const domains = new Set();
  for (const [index, raw] of text.split(/\r?\n/).entries()) {
    const domain = raw.trim().toLowerCase().replace(/\.$/, "");
    if (!domain) continue;
    const labels = domain.split(".");
    if (domain.length > 253 || labels.length < 2 || /^\d+$/.test(labels.at(-1)) ||
        labels.some(label => !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label))) {
      throw new Error(`Line ${index + 1} must contain a domain without a URL, port, or wildcard.`);
    }
    domains.add(domain);
    if (domains.size > 200) throw new Error("Enter up to 200 domains.");
  }
  return [...domains].sort();
}

export function buildBlockRule(domains) {
  return {
    id: blockRuleID,
    priority: 10,
    action: {type: "block"},
    condition: {requestDomains: domains, resourceTypes: ["main_frame", "sub_frame"]},
  };
}
