(function () {
  "use strict";

  if (window.top !== window) {
    return;
  }

  // The bridge and token are captured before page scripts run so that page
  // code cannot read them or replace the call path used by the toolbar.
  const bridge = window.__webview__;
  if (!bridge || typeof bridge.call !== "function") {
    return;
  }
  const bridgeCall = bridge.call.bind(bridge);
  const commandToken = __COMMAND_TOKEN__;
  const toolbarMarkup = __TOOLBAR_MARKUP__;
  const sendCommand = (action, argument) =>
    bridgeCall("goobs_command", commandToken, action, argument || "");

  const installToolbar = () => {
    if (document.getElementById("goobs-browser-toolbar")) {
      return;
    }

    const host = document.createElement("div");
    host.id = "goobs-browser-toolbar";
    host.style.cssText = "position:fixed;top:0;left:0;right:0;z-index:2147483647;";
    document.documentElement.appendChild(host);

    const shadowRoot = host.attachShadow({ mode: "closed" });
    shadowRoot.innerHTML = toolbarMarkup;
    document.documentElement.style.paddingTop = host.getBoundingClientRect().height + "px";

    const form = shadowRoot.getElementById("navigation");
    const address = shadowRoot.getElementById("url");
    const goButton = shadowRoot.getElementById("go");
    const pageSize = shadowRoot.getElementById("page-size");
    const status = shadowRoot.getElementById("status");

    const updateAddress = () => {
      address.value = window.location.href;
    };
    const setLoading = (loading) => {
      goButton.classList.toggle("loading", loading);
      goButton.disabled = loading;
      goButton.setAttribute("aria-label", loading ? "Loading page" : "Go");
      goButton.setAttribute("aria-busy", String(loading));
    };
    const updatePageSize = () => {
      const navigationEntry = performance.getEntriesByType("navigation")[0];
      const pageBytes = navigationEntry
        ? navigationEntry.transferSize || navigationEntry.encodedBodySize || navigationEntry.decodedBodySize || 0
        : 0;
      if (!pageBytes) {
        pageSize.textContent = "Page Size: unavailable";
        return;
      }
      pageSize.textContent = "Page Size: " + (pageBytes / 1048576).toFixed(2) + " MB";
    };
    const run = async (action, argument, showLoading) => {
      status.textContent = "";
      setLoading(showLoading);
      try {
        const resultURL = await sendCommand(action, argument);
        if (resultURL) {
          address.value = resultURL;
        }
      } catch (error) {
        setLoading(false);
        status.textContent = error instanceof Error ? error.message : String(error);
      }
    };

    // Back and forward can finish without a page load, so the new document
    // shows its own loading state instead of the toolbar forcing one.
    shadowRoot.getElementById("back").addEventListener("click", () => run("back", "", false));
    shadowRoot.getElementById("forward").addEventListener("click", () => run("forward", "", false));
    shadowRoot.getElementById("refresh").addEventListener("click", () => run("refresh", "", true));
    shadowRoot.getElementById("cache-refresh").addEventListener("click", () =>
      run("cache_refresh", window.location.href, true));
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      run("navigate", address.value, true);
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "F5") {
        event.preventDefault();
        run("refresh", "", true);
      }
    });
    const finishSameDocumentNavigation = () => {
      setLoading(false);
      updateAddress();
    };
    window.addEventListener("hashchange", finishSameDocumentNavigation);
    window.addEventListener("popstate", finishSameDocumentNavigation);
    window.addEventListener("load", () => {
      setLoading(false);
      updateAddress();
      updatePageSize();
    }, { once: true });
    updateAddress();
    setLoading(document.readyState !== "complete");
  };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", installToolbar, { once: true });
    return;
  }
  installToolbar();
})();
