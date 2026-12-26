import {blockPageAccess, browserRulesLock, refreshBlockPages} from "./block-page-rules.mjs";

const api = globalThis.browser ?? globalThis.chrome;
const openPanelWindow = () => api.windows.create({
  url: api.runtime.getURL("settings.html"),
  type: "popup",
  width: 400,
  height: 760,
});

if (api.sidebarAction?.toggle) {
  api.action.onClicked.addListener(() => api.sidebarAction.toggle());
} else if (api.sidePanel?.setPanelBehavior) {
  api.sidePanel.setPanelBehavior({openPanelOnActionClick: true}).catch(error => {
    console.error("Could not configure the AEGIS sidebar.", error);
    api.action.onClicked.addListener(openPanelWindow);
  });
} else {
  api.action.onClicked.addListener(openPanelWindow);
}

api.permissions.onRemoved.addListener(({origins}) => {
  if (!origins?.some(origin => blockPageAccess.origins.includes(origin) || origin === "<all_urls>")) return;
  navigator.locks.request(browserRulesLock, () => refreshBlockPages(api)).catch(error => {
    console.error("Could not refresh AEGIS blocked-page rules.", error);
  });
});
