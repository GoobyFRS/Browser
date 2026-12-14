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

  // Popups would open an uncontrolled window without the toolbar, so new-window
  // requests load in this window through the validated navigate command.
  const openInThisWindow = (target, retry = true) => {
    let absoluteTarget;
    try {
      absoluteTarget = new URL(String(target), document.baseURI).href;
    } catch (error) {
      return;
    }
    sendCommand("navigate", absoluteTarget).catch(() => {
      // A rate-limited command is retried once so a quick click is not lost.
      if (retry) {
        setTimeout(() => openInThisWindow(target, false), 250);
      }
    });
  };
  try {
    Object.defineProperty(window, "open", {
      value: (target) => {
        if (target) {
          openInThisWindow(target);
        }
        return null;
      },
      writable: false,
      configurable: false,
    });
  } catch (error) {
    // A non-configurable window.open cannot be replaced; the click handler below still applies.
  }
  document.addEventListener("click", (event) => {
    if (event.button !== 0) {
      return;
    }
    const link = event.composedPath().find((node) =>
      node instanceof Element && node.hasAttribute("target") && node.hasAttribute("href"));
    if (!link || (link.getAttribute("target") || "").toLowerCase() !== "_blank") {
      return;
    }
    event.preventDefault();
    openInThisWindow(link.getAttribute("href"));
  }, true);

  const installToolbar = () => {
    if (document.getElementById("goobs-browser-toolbar")) {
      return;
    }

    const host = document.createElement("div");
    host.id = "goobs-browser-toolbar";
    document.documentElement.appendChild(host);

    // Inline important declarations win over page stylesheets, so a page
    // cannot hide or move the toolbar with CSS.
    const hostStyle = "position:fixed!important;top:0!important;left:0!important;right:0!important;" +
      "z-index:2147483647!important;display:block!important;visibility:visible!important;" +
      "opacity:1!important;transform:none!important;height:auto!important;max-height:none!important;" +
      "overflow:visible!important;pointer-events:auto!important;";
    host.setAttribute("style", hostStyle);
    // The restore budget stops a hostile page from forcing an endless loop.
    let restoreBudget = 100;
    setInterval(() => { restoreBudget = 100; }, 1000);
    const guardToolbar = new MutationObserver(() => {
      if (restoreBudget <= 0) {
        return;
      }
      restoreBudget -= 1;
      if (host.parentNode !== document.documentElement) {
        document.documentElement.appendChild(host);
      }
      if (host.getAttribute("style") !== hostStyle) {
        host.setAttribute("style", hostStyle);
      }
    });
    guardToolbar.observe(document.documentElement, { childList: true });
    guardToolbar.observe(host, { attributes: true });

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
