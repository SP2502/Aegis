const button = document.querySelector("#open-sidebar");
const api = globalThis.browser ?? globalThis.chrome;
const openControls = api.sidebarAction?.open
  ? () => api.sidebarAction.open()
  : api.sidePanel?.open
    ? () => api.sidePanel.open({windowId: api.windows.WINDOW_ID_CURRENT})
    : () => api.windows.create({url: api.runtime.getURL("settings.html"), type: "popup", width: 400, height: 760});

button.addEventListener("click", () => {
  openControls().catch(() => {
    document.querySelector("#blocked-status").textContent = "Use the AEGIS toolbar icon to open protection controls.";
  });
});
