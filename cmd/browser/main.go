package main

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/crgimenes/glaze"
)

const initialURL = "https://example.com"

const toolbarMarkup = `<style>
  :host { color-scheme: dark; }
  * { box-sizing: border-box; }
  .toolbar {
    display: flex;
    gap: 8px;
    padding: 10px;
    border: 2px solid;
    border-color: #777 #111 #111 #777;
    background: #2b2b2b;
    box-shadow: inset 1px 1px #4d4d4d;
    font: 14px system-ui, sans-serif;
  }
  .navigation-button {
    min-width: 38px;
    padding: 8px 10px;
  }
  .refresh { background: #1f7a3a; }
  .cache-refresh { background: #a52a2a; }
  #url {
    flex: 1;
    min-width: 0;
    padding: 8px 10px;
    border: 2px inset #777;
    border-radius: 0;
    background: #181818;
    color: #f0f0f0;
    font: inherit;
  }
  #url:focus {
    outline: 1px dotted #fff;
    outline-offset: -4px;
  }
  button {
    padding: 8px 16px;
    border: 2px solid;
    border-color: #777 #111 #111 #777;
    border-radius: 0;
    background: #4b4b4b;
    color: #f0f0f0;
    font: inherit;
    cursor: pointer;
    box-shadow: inset 1px 1px #666;
  }
  button:hover { background: #5a5a5a; }
  .refresh:hover { background: #286f3e; }
  .cache-refresh:hover { background: #9a3838; }
  button:active {
    border-color: #111 #777 #777 #111;
    box-shadow: inset 1px 1px #222;
    padding-top: 9px;
    padding-left: 17px;
  }
  button:focus-visible {
    outline: 1px dotted #fff;
    outline-offset: -4px;
  }
  button:disabled { opacity: .65; cursor: wait; }
  #go {
    min-width: 64px;
    position: relative;
  }
  #go.loading {
    color: transparent;
  }
  #go.loading::after {
    position: absolute;
    top: 50%;
    left: 50%;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: conic-gradient(
      #ff4d4d 0 16%,
      #ffb84d 16% 32%,
      #fff34d 32% 48%,
      #4dff88 48% 64%,
      #4db8ff 64% 80%,
      #b84dff 80% 100%
    );
    content: "";
    transform: translate(-50%, -50%);
    animation: beach-ball-spin 0.8s linear infinite;
  }
  @keyframes beach-ball-spin {
    to { transform: translate(-50%, -50%) rotate(360deg); }
  }
  @media (prefers-reduced-motion: reduce) {
    #go.loading::after { animation: none; }
  }
  #status {
    max-width: 30%;
    overflow: hidden;
    color: #ff8f8f;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  #page-size {
    color: #c0c0c0;
    font-size: 12px;
    white-space: nowrap;
  }
</style>
<form class="toolbar" id="navigation">
  <button class="navigation-button" id="back" type="button" aria-label="Go back" title="Back">&larr;</button>
  <button class="navigation-button" id="forward" type="button" aria-label="Go forward" title="Forward">&rarr;</button>
  <button class="navigation-button refresh" id="refresh" type="button" aria-label="Refresh page" title="Refresh (F5)">&#x21bb;</button>
  <button class="navigation-button cache-refresh" id="cache-refresh" type="button" aria-label="Refresh page and bypass cache" title="Refresh and bypass cache">&#x21bb;</button>
  <input id="url" type="text" inputmode="url" autocomplete="off" spellcheck="false" aria-label="URL">
  <button id="go" type="submit">GO</button>
  <span id="page-size">Page Size: unavailable</span>
  <span id="status" role="status" aria-live="polite"></span>
</form>`

const toolbarScript = `
(function () {
  if (window.top !== window) {
    return;
  }

  const installToolbar = () => {
    if (document.getElementById("goobs-browser-toolbar")) {
      return;
    }

    const host = document.createElement("div");
    host.id = "goobs-browser-toolbar";
    host.style.cssText = "position:fixed;top:0;left:0;right:0;z-index:2147483647;";
    document.documentElement.style.paddingTop = "74px";
    document.documentElement.appendChild(host);

    const shadowRoot = host.attachShadow({ mode: "closed" });
    shadowRoot.innerHTML = __TOOLBAR_MARKUP__;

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

    shadowRoot.getElementById("back").addEventListener("click", () => {
      setLoading(true);
      window.go_back();
    });
    shadowRoot.getElementById("forward").addEventListener("click", () => {
      setLoading(true);
      window.go_forward();
    });
    shadowRoot.getElementById("refresh").addEventListener("click", () => {
      setLoading(true);
      window.refresh();
    });
    shadowRoot.getElementById("cache-refresh").addEventListener("click", async () => {
      setLoading(true);
      try {
        address.value = await window.cache_refresh(window.location.href);
      } catch (error) {
        setLoading(false);
        status.textContent = error instanceof Error ? error.message : String(error);
      }
    });

    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      status.textContent = "";
      setLoading(true);
      try {
        address.value = await window.navigate(address.value);
      } catch (error) {
        setLoading(false);
        status.textContent = error instanceof Error ? error.message : String(error);
      }
    });

    document.addEventListener("keydown", (event) => {
      if (event.key !== "F5") {
        return;
      }
      event.preventDefault();
      setLoading(true);
      window.refresh();
    });
    window.addEventListener("hashchange", updateAddress);
    window.addEventListener("popstate", updateAddress);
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
`

func main() {
	window, err := glaze.New(true)
	if err != nil {
		log.Fatal(err)
	}
	defer window.Destroy()

	window.SetTitle("Goobs Browser")
	window.SetSize(1280, 800, glaze.HintNone)
	window.Init(strings.Replace(toolbarScript, "__TOOLBAR_MARKUP__", strconv.Quote(toolbarMarkup), 1))

	if err := bindBrowserActions(window); err != nil {
		log.Fatal(err)
	}

	window.Navigate(initialURL)
	window.Run()
}

func bindBrowserActions(window glaze.WebView) error {
	if err := window.Bind("navigate", func(rawURL string) (string, error) {
		normalizedURL, err := normalizeURL(rawURL)
		if err != nil {
			return "", err
		}
		window.Dispatch(func() {
			window.Navigate(normalizedURL)
		})
		return normalizedURL, nil
	}); err != nil {
		return fmt.Errorf("bind navigate: %w", err)
	}

	if err := window.Bind("go_back", func() {
		window.Dispatch(window.GoBack)
	}); err != nil {
		return fmt.Errorf("bind go_back: %w", err)
	}

	if err := window.Bind("go_forward", func() {
		window.Dispatch(window.GoForward)
	}); err != nil {
		return fmt.Errorf("bind go_forward: %w", err)
	}

	if err := window.Bind("refresh", func() {
		window.Dispatch(window.Reload)
	}); err != nil {
		return fmt.Errorf("bind refresh: %w", err)
	}

	if err := window.Bind("cache_refresh", func(rawURL string) (string, error) {
		cacheBustedURL, err := buildCacheBustedURL(rawURL)
		if err != nil {
			return "", err
		}
		window.Dispatch(func() {
			window.Navigate(cacheBustedURL)
		})
		return cacheBustedURL, nil
	}); err != nil {
		return fmt.Errorf("bind cache_refresh: %w", err)
	}

	return nil
}

func normalizeURL(rawURL string) (string, error) {
	normalizedURL := strings.TrimSpace(rawURL)
	if normalizedURL == "" {
		return "", errors.New("enter a URL")
	}

	if !strings.Contains(normalizedURL, "://") {
		normalizedURL = "https://" + normalizedURL
	}

	parsedURL, err := url.Parse(normalizedURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return "", errors.New("URL must use http or https")
	}
	if parsedURL.Host == "" || parsedURL.User != nil {
		return "", errors.New("URL must include a valid host")
	}

	return parsedURL.String(), nil
}

func buildCacheBustedURL(rawURL string) (string, error) {
	normalizedURL, err := normalizeURL(rawURL)
	if err != nil {
		return "", err
	}

	parsedURL, err := url.Parse(normalizedURL)
	if err != nil {
		return "", fmt.Errorf("parse URL for cache refresh: %w", err)
	}
	query := parsedURL.Query()
	query.Set("_cache_buster", strconv.FormatInt(time.Now().UnixNano(), 10))
	parsedURL.RawQuery = query.Encode()

	return parsedURL.String(), nil
}
