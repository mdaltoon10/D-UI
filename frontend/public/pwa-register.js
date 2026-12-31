(() => {
  window.__DUI_INSTALL_PROMPT__ = window.__DUI_INSTALL_PROMPT__ || null;

  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    window.__DUI_INSTALL_PROMPT__ = event;
    window.dispatchEvent(new CustomEvent("dui:install-prompt-ready"));
  });

  window.addEventListener("appinstalled", () => {
    window.__DUI_INSTALL_PROMPT__ = null;
    window.dispatchEvent(new CustomEvent("dui:app-installed"));
  });

  if (!("serviceWorker" in navigator)) return;
  const script = document.currentScript;
  if (!(script instanceof HTMLScriptElement)) return;
  const scriptUrl = new URL(script.src, window.location.href);
  const baseUrl = new URL("./", scriptUrl);
  const workerUrl = new URL("service-worker.js", baseUrl);
  navigator.serviceWorker
    .register(workerUrl.pathname, {
      scope: baseUrl.pathname,
    })
    .catch(() => {});
})();
