(function () {
  "use strict";

  if (window.top !== window) {
    return;
  }

  // Everything the reporter needs is captured before page scripts run, so
  // page code cannot swap in its own functions to read the command token.
  const webview = window.chrome && window.chrome.webview;
  if (!webview || typeof webview.postMessage !== "function") {
    return;
  }
  const post = webview.postMessage.bind(webview);
  const stringify = JSON.stringify.bind(JSON);
  const schedule = window.setInterval.bind(window);
  const delay = window.setTimeout.bind(window);
  const getEntries = performance.getEntriesByType.bind(performance);
  const now = performance.now.bind(performance);
  const timeOrigin = performance.timeOrigin;
  const readyStateOf = Object.getOwnPropertyDescriptor(Document.prototype, "readyState").get;
  const resolveURL = (value, base) => new URL(String(value), base).href;
  const commandToken = __COMMAND_TOKEN__;
  let messageCount = 0;

  const send = (action, argument) => {
    messageCount += 1;
    post(stringify({
      id: "n" + messageCount,
      method: "goobs_command",
      params: [commandToken, action, argument],
    }));
  };

  const pageBytes = () => {
    const entry = getEntries("navigation")[0];
    if (!entry) {
      return 0;
    }
    return entry.transferSize || entry.encodedBodySize || entry.decodedBodySize || 0;
  };

  let lastReport = "";
  const report = () => {
    const loading = readyStateOf.call(document) !== "complete";
    const body = stringify({
      url: window.location.href,
      loading: loading,
      pageBytes: loading ? 0 : pageBytes(),
      time: timeOrigin + now(),
    });
    if (body === lastReport) {
      return;
    }
    lastReport = body;
    send("report", body);
  };

  // Popups would open an uncontrolled window, so new-window requests load in
  // this window through the validated navigate command.
  const openInThisWindow = (target) => {
    try {
      send("navigate", resolveURL(target, document.baseURI));
    } catch (error) {
      // An unparsable target is ignored.
    }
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

  report();
  document.addEventListener("readystatechange", report);
  window.addEventListener("load", () => delay(report, 0));
  window.addEventListener("hashchange", report);
  window.addEventListener("popstate", report);
  schedule(report, 500);
})();
