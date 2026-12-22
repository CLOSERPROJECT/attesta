import "./styles.css";

const themeStorageKey = "attesta_theme";
const themeToggle = document.getElementById("theme-toggle");

// Nested <dialog> showModal() focuses the in-flow box and can scroll the page;
// restore scroll so opening a modal never jumps the document.
const nativeDialogShowModal = HTMLDialogElement.prototype.showModal;
HTMLDialogElement.prototype.showModal = function showModal(...args) {
  const { scrollX, scrollY } = window;
  const result = nativeDialogShowModal.apply(this, args);
  const restore = () => window.scrollTo(scrollX, scrollY);
  restore();
  requestAnimationFrame(restore);
  return result;
};

// The page locale, not the browser's, so dates match the rest of the copy.
const localDateTimeFormat = new Intl.DateTimeFormat(document.documentElement.lang || undefined, {
  dateStyle: "medium",
  timeStyle: "short",
});

const formatLocalDateTimeLabel = (value) => {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return null;
  }
  return localDateTimeFormat.format(date);
};

const formatLocalDateTimes = (root = document) => {
  const scope = root instanceof Element || root instanceof Document ? root : document;
  for (const node of scope.querySelectorAll("time.js-local-datetime[datetime]")) {
    if (!(node instanceof HTMLTimeElement)) {
      continue;
    }
    const iso = (node.getAttribute("datetime") || "").trim();
    if (!iso) {
      continue;
    }
    const label = formatLocalDateTimeLabel(iso);
    if (label) {
      node.textContent = label;
    }
  }
};

const getPreferredTheme = () => {
  try {
    const stored = localStorage.getItem(themeStorageKey);
    if (stored === "light" || stored === "dark") {
      return stored;
    }
  } catch (err) {}

  if (
    window.matchMedia &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  ) {
    return "dark";
  }

  return "light";
};

const applyTheme = (theme) => {
  document.documentElement.dataset.theme = theme;
  if (themeToggle) {
    const nextThemeLabel = theme === "dark" ? "light" : "dark";
    themeToggle.setAttribute("aria-label", `Switch to ${nextThemeLabel} theme`);
    themeToggle.setAttribute("title", `Switch to ${nextThemeLabel} theme`);
  }
};

const setTheme = (theme) => {
  applyTheme(theme);
  try {
    localStorage.setItem(themeStorageKey, theme);
  } catch (err) {}
};

applyTheme(getPreferredTheme());

if (themeToggle) {
  themeToggle.addEventListener("click", () => {
    const current = document.documentElement.dataset.theme;
    setTheme(current === "dark" ? "light" : "dark");
  });
}

// Org stream View preview: thin DOM adapter around PreviewHandshake steps
// (app/src/lib/preview-handshake.ts). Wire TYPE/SOURCE locked by vitest contract.
//
// Message protocol (same-origin only):
//   { type: "attesta:org-preview-ready", source: "attesta-org-preview" }
// Host checks event.source === iframe.contentWindow and event.origin.
(() => {
  const PREVIEW_READY_TYPE = "attesta:org-preview-ready";
  const PREVIEW_READY_SOURCE = "attesta-org-preview";
  const SLOW_HINT_MS = 8_000;
  const READY_TIMEOUT_MS = 12_000;

  const dialog = document.getElementById("stream-preview-dialog");
  if (!(dialog instanceof HTMLDialogElement)) {
    return;
  }
  const frameBody = dialog.querySelector(".stream-preview-body--iframe");
  const iframe = dialog.querySelector("[data-stream-preview-iframe]");
  const loading = dialog.querySelector("[data-stream-preview-loading]");
  if (
    !(frameBody instanceof HTMLElement) ||
    !(iframe instanceof HTMLIFrameElement) ||
    !(loading instanceof HTMLElement)
  ) {
    return;
  }

  const loadingText = loading.querySelector(
    "[data-stream-preview-loading-text]",
  );
  const labelLoading = loading.dataset.labelLoading || "";
  const labelSlow = loading.dataset.labelSlow || "";

  // Mirrored createHostPreviewHandshake (no cross-package import from web).
  let slowHintTimeout = 0;
  let readyTimeout = 0;
  let revealed = false;

  const setLoadingCopy = (kind) => {
    const label = kind === "slow" ? labelSlow : labelLoading;
    if (loadingText instanceof HTMLElement && label) {
      loadingText.textContent = label;
    }
  };

  const dispose = () => {
    if (slowHintTimeout) {
      window.clearTimeout(slowHintTimeout);
      slowHintTimeout = 0;
    }
    if (readyTimeout) {
      window.clearTimeout(readyTimeout);
      readyTimeout = 0;
    }
  };

  const reveal = () => {
    if (revealed) {
      return;
    }
    revealed = true;
    dispose();
    frameBody.dataset.previewState = "ready";
  };

  const reset = () => {
    revealed = false;
    frameBody.dataset.previewState = "loading";
    setLoadingCopy("loading");
    dispose();
    slowHintTimeout = window.setTimeout(() => {
      if (!revealed) {
        setLoadingCopy("slow");
      }
    }, SLOW_HINT_MS);
    readyTimeout = window.setTimeout(reveal, READY_TIMEOUT_MS);
  };

  const acceptMessage = (data) => {
    if (
      !data ||
      typeof data !== "object" ||
      data.type !== PREVIEW_READY_TYPE ||
      data.source !== PREVIEW_READY_SOURCE
    ) {
      return false;
    }
    reveal();
    return true;
  };

  const onClosed = () => {
    dispose();
  };

  const onOpened = ({ themeBooted, hasSrc }) => {
    if (!themeBooted) {
      if (!revealed) {
        reset();
      }
      return { reloadSrc: false };
    }
    if (!hasSrc) {
      return { reloadSrc: false };
    }
    reset();
    return { reloadSrc: true };
  };

  iframe.addEventListener("load", () => {
    iframe.dataset.themeBooted = "1";
  });

  window.addEventListener("message", (event) => {
    if (event.source !== iframe.contentWindow) {
      return;
    }
    if (event.origin !== window.location.origin) {
      return;
    }
    acceptMessage(event.data);
  });

  dialog.addEventListener("toggle", () => {
    if (!dialog.open) {
      onClosed();
      return;
    }
    const src = iframe.getAttribute("src");
    const { reloadSrc } = onOpened({
      themeBooted: iframe.dataset.themeBooted === "1",
      hasSrc: Boolean(src),
    });
    if (reloadSrc && src) {
      iframe.src = src;
    }
  });

  if (dialog.open) {
    reset();
  }
})();
const resolveAbsoluteURL = (value) => {
  try {
    return new URL(value, window.location.origin).toString();
  } catch (_err) {
    return value;
  }
};

const shareLink = async (button) => {
  if (!(button instanceof HTMLButtonElement)) {
    return;
  }
  const rawURL = button.dataset.shareUrl;
  if (!rawURL) {
    return;
  }
  const absoluteURL = resolveAbsoluteURL(rawURL);
  const shareLabel = button.dataset.shareLabel || "link";
  if (navigator.share) {
    try {
      await navigator.share({ url: absoluteURL });
      return;
    } catch (err) {
      if (
        err &&
        typeof err === "object" &&
        "name" in err &&
        err.name === "AbortError"
      ) {
        return;
      }
    }
  }
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(absoluteURL);
      const originalText = button.textContent || `Share ${shareLabel}`;
      button.textContent = "Copied";
      window.setTimeout(() => {
        button.textContent = originalText;
      }, 1200);
      return;
    } catch (_err) {}
  }
  window.prompt(`Copy ${shareLabel}:`, absoluteURL);
};

const copyLinkValue = async (button) => {
  if (!(button instanceof HTMLButtonElement)) {
    return;
  }
  const rawURL = button.dataset.copyLink;
  if (!rawURL) {
    return;
  }
  const absoluteURL = resolveAbsoluteURL(rawURL);
  const label = button.dataset.copyLabel || "link";
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(absoluteURL);
      const originalText = button.textContent || "Copy";
      button.textContent = "Copied";
      window.setTimeout(() => {
        button.textContent = originalText;
      }, 1200);
      return;
    } catch (_err) {}
  }
  window.prompt(`Copy ${label}:`, absoluteURL);
};

const TOAST_DISMISS_MS = 3000;
const TOAST_MAX = 3;

function toastHost() {
  return document.getElementById("toast-host");
}

function dismissToast(el) {
  if (!(el instanceof HTMLElement) || el.dataset.toastDismissing === "1") {
    return;
  }
  el.dataset.toastDismissing = "1";
  el.classList.add("toast-exit");
  window.setTimeout(() => {
    el.remove();
  }, 240);
}

const TOAST_SELECTOR = ".confirmation[data-toast], .error[data-toast]";

function enforceToastCap(host) {
  const items = [...host.querySelectorAll(TOAST_SELECTOR)];
  while (items.length > TOAST_MAX) {
    const oldest = items.pop();
    if (oldest) {
      oldest.remove();
    }
  }
}

function promoteToasts(root = document) {
  const host = toastHost();
  if (!(host instanceof HTMLElement)) {
    return;
  }
  const scope = root instanceof Element || root instanceof Document ? root : document;
  const nodes = scope.querySelectorAll?.(TOAST_SELECTOR) ?? [];
  for (const node of nodes) {
    if (!(node instanceof HTMLElement)) {
      continue;
    }
    if (host.contains(node)) {
      continue;
    }
    node.classList.add("toast-enter");
    host.prepend(node);
    enforceToastCap(host);
    // Double rAF so the enter state paints before transitioning to rest.
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        node.classList.remove("toast-enter");
      });
    });
    node.addEventListener(
      "click",
      () => {
        dismissToast(node);
      },
      { once: true },
    );
    window.setTimeout(() => {
      dismissToast(node);
    }, TOAST_DISMISS_MS);
  }
}

const createRolePill = (label, palette) => {
  const pill = document.createElement("span");
  pill.className = "pill pill-sm role-pill";
  if (palette) {
    pill.setAttribute("data-role-palette", palette);
  }
  pill.textContent = label;
  return pill;
};

const closeRolePickers = (root = document, except = null) => {
  const scope =
    root instanceof Element || root instanceof Document ? root : document;
  for (const picker of scope.querySelectorAll("[data-role-picker]")) {
    if (picker === except) {
      continue;
    }
    const menu = picker.querySelector("[data-role-picker-menu]");
    const toggle = picker.querySelector("[data-role-picker-toggle]");
    if (!menu || !toggle) {
      continue;
    }
    menu.hidden = true;
    toggle.setAttribute("aria-expanded", "false");
  }
};

const initRolePickers = (root = document) => {
  const scope =
    root instanceof Element || root instanceof Document ? root : document;
  for (const picker of scope.querySelectorAll("[data-role-picker]")) {
    if (!(picker instanceof HTMLElement)) {
      continue;
    }
    if (picker.dataset.rolePickerReady === "true") {
      continue;
    }
    const toggle = picker.querySelector("[data-role-picker-toggle]");
    const toggleLabel = picker.querySelector("[data-role-picker-toggle-label]");
    const menu = picker.querySelector("[data-role-picker-menu]");
    const search = picker.querySelector("[data-role-picker-search]");
    const searchClear = picker.querySelector("[data-role-picker-search-clear]");
    const empty = picker.querySelector("[data-role-picker-empty]");
    const hiddenInputs = picker.querySelector("[data-role-picker-hidden-inputs]");
    const optionsList = picker.querySelector(".roles-picker-options");
    const optionButtons = Array.from(
      picker.querySelectorAll("[data-role-picker-option]"),
    );
    if (!toggle || !toggleLabel) {
      continue;
    }

    picker.dataset.rolePickerReady = "true";

    const selected = new Set();
    for (const button of optionButtons) {
      if (button.getAttribute("data-selected") === "true") {
        const value = button.getAttribute("data-value");
        if (value) {
          selected.add(value);
        }
      }
    }

    const syncHiddenInputs = () => {
      if (!hiddenInputs) {
        return;
      }
      hiddenInputs.innerHTML = "";
      for (const button of optionButtons) {
        const value = button.getAttribute("data-value");
        if (!value || !selected.has(value)) {
          continue;
        }
        const input = document.createElement("input");
        input.type = "hidden";
        input.name = "roles";
        input.value = value;
        hiddenInputs.appendChild(input);
      }
    };

    const syncSubmit = () => {
      if (!picker.hasAttribute("data-role-picker-require-selection")) {
        return;
      }
      const form = picker.closest("form");
      const submit = form?.querySelector("[data-role-picker-submit]");
      if (!(submit instanceof HTMLButtonElement)) {
        return;
      }
      submit.disabled = selected.size === 0 || optionButtons.length === 0;
    };

    const updateToggleLabel = () => {
      toggleLabel.replaceChildren();
      if (optionButtons.length === 0) {
        toggleLabel.textContent = picker.dataset.rolePickerEmptyLabel ?? "";
        return;
      }
      if (selected.size === 0) {
        toggleLabel.textContent = picker.dataset.rolePickerPlaceholder ?? "";
        return;
      }
      for (const button of optionButtons) {
        const value = button.getAttribute("data-value");
        if (!value || !selected.has(value)) {
          continue;
        }
        const label = button.getAttribute("data-label") || value;
        const palette = button.getAttribute("data-palette") || "";
        toggleLabel.appendChild(createRolePill(label, palette));
      }
    };

    const updateOptionState = () => {
      for (const button of optionButtons) {
        const value = button.getAttribute("data-value");
        const isSelected = !!value && selected.has(value);
        button.setAttribute("aria-pressed", isSelected ? "true" : "false");
        button.classList.toggle("is-selected", isSelected);
      }
    };

    const applySearchFilter = () => {
      const query = search ? search.value.trim().toLowerCase() : "";
      let visibleCount = 0;
      for (const button of optionButtons) {
        const item = button.closest("li");
        const label = (button.getAttribute("data-label") || "").toLowerCase();
        const match = query === "" || label.includes(query);
        if (item) {
          item.hidden = !match;
        }
        if (match) {
          visibleCount += 1;
        }
      }
      if (optionsList) {
        optionsList.hidden = visibleCount === 0;
      }
      if (empty) {
        empty.hidden = visibleCount > 0;
      }
      if (searchClear instanceof HTMLElement) {
        searchClear.hidden = !search || search.value.length === 0;
      }
    };

    if (optionButtons.length === 0) {
      toggleLabel.textContent = picker.dataset.rolePickerEmptyLabel ?? "";
      toggle.disabled = true;
      if (menu) {
        menu.hidden = true;
      }
      syncSubmit();
      continue;
    }

    if (!menu || !hiddenInputs) {
      continue;
    }

    toggle.addEventListener("click", () => {
      const isOpen = !menu.hidden;
      closeRolePickers(document, picker);
      menu.hidden = isOpen;
      toggle.setAttribute("aria-expanded", isOpen ? "false" : "true");
      if (!isOpen && search) {
        search.focus();
      }
    });

    for (const button of optionButtons) {
      button.addEventListener("click", () => {
        const value = button.getAttribute("data-value");
        if (!value) {
          return;
        }
        if (selected.has(value)) {
          selected.delete(value);
        } else {
          selected.add(value);
        }
        updateOptionState();
        updateToggleLabel();
        syncHiddenInputs();
        syncSubmit();
      });
    }

    if (search) {
      search.addEventListener("input", applySearchFilter);
    }

    if (searchClear instanceof HTMLButtonElement && search) {
      searchClear.addEventListener("click", (event) => {
        event.preventDefault();
        event.stopPropagation();
        search.value = "";
        search.dispatchEvent(new Event("input", { bubbles: true }));
        search.focus();
      });
    }

    updateOptionState();
    updateToggleLabel();
    syncHiddenInputs();
    syncSubmit();
    applySearchFilter();
  }
};

const openAutoOpenDialogs = (root = document) => {
  const scope = root instanceof Element || root instanceof Document ? root : document;
  for (const dialog of scope.querySelectorAll("dialog[data-auto-open]")) {
    if (!(dialog instanceof HTMLDialogElement) || dialog.open) {
      continue;
    }
    if (typeof dialog.showModal === "function") {
      dialog.showModal();
    } else {
      dialog.setAttribute("open", "");
    }
  }
};

document.addEventListener("DOMContentLoaded", () => {
  formatLocalDateTimes(document);
  promoteToasts(document);
  initRolePickers(document);
  openAutoOpenDialogs(document);
});

document.addEventListener("click", (event) => {
  const target = event.target;
  if (!(target instanceof Element)) {
    return;
  }
  const openDropdowns = document.querySelectorAll(".account-menu[open]");
  for (const dropdown of openDropdowns) {
    if (!dropdown.contains(target)) {
      dropdown.removeAttribute("open");
    }
  }
  if (!target.closest("[data-role-picker]")) {
    closeRolePickers(document);
  }
});

document.body.addEventListener("htmx:afterSwap", (event) => {
  if (event.target instanceof Element) {
    formatLocalDateTimes(event.target);
    promoteToasts(event.target);
    initRolePickers(event.target);
    openAutoOpenDialogs(event.target);
  }
  if (event.detail?.target?.id === "platform-admin-categories") {
    const form = document.getElementById("categories-editor-form");
    form?.scrollIntoView({ block: "nearest", behavior: "smooth" });
    for (const picker of event.target.querySelectorAll(
      "[data-taxonomy-icon-picker]",
    )) {
      if (!(picker instanceof HTMLElement)) {
        continue;
      }
      const grid = picker.querySelector(".platform-admin-taxonomy-icon-grid");
      if (grid instanceof HTMLElement) {
        grid.hidden = !picker.classList.contains("is-open");
      }
    }
  }
});

// Sticky category headers jump above the viewport when their accordion collapses
// while stuck. Scroll the details to the sticky edge before close so the header
// stays on-screen instead of leaping to the next category.
document.addEventListener(
  "click",
  (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const summary = target.closest(
      "summary.platform-admin-taxonomy-category-head",
    );
    if (!(summary instanceof HTMLElement)) {
      return;
    }
    if (target.closest("button, a, input, select, textarea, label")) {
      return;
    }
    const details = summary.closest(
      "details.platform-admin-taxonomy-category-details",
    );
    if (!(details instanceof HTMLDetailsElement) || !details.open) {
      return;
    }
    const stickyTop = 0;
    const detailsTop = details.getBoundingClientRect().top;
    if (detailsTop >= stickyTop - 1) {
      return;
    }
    window.scrollTo({
      top: window.scrollY + detailsTop - stickyTop,
      behavior: "instant",
    });
  },
  true,
);

document.body.addEventListener("click", (event) => {
  const target = event.target;
  if (!(target instanceof Element)) {
    return;
  }
  const copyLinkButton = target.closest(".js-copy-link");
  if (copyLinkButton instanceof HTMLButtonElement) {
    event.preventDefault();
    void copyLinkValue(copyLinkButton);
    return;
  }
  const shareButton = target.closest(".js-share-link");
  if (!(shareButton instanceof HTMLButtonElement)) {
    const pickerToggle = target.closest("[data-taxonomy-icon-picker-toggle]");
    if (pickerToggle instanceof HTMLButtonElement) {
      event.preventDefault();
      const picker = pickerToggle.closest("[data-taxonomy-icon-picker]");
      if (picker instanceof HTMLElement) {
        const open = picker.classList.toggle("is-open");
        pickerToggle.setAttribute("aria-expanded", open ? "true" : "false");
        const grid = picker.querySelector(".platform-admin-taxonomy-icon-grid");
        if (grid instanceof HTMLElement) {
          grid.hidden = !open;
        }
      }
      return;
    }
    const iconOption = target.closest("[data-taxonomy-icon-option]");
    if (iconOption instanceof HTMLElement) {
      event.preventDefault();
      const picker = iconOption.closest("[data-taxonomy-icon-picker]");
      if (!(picker instanceof HTMLElement)) {
        return;
      }
      const key = (iconOption.dataset.taxonomyIconOption || "").trim();
      const hidden = picker.querySelector('input[name="icon"]');
      if (hidden instanceof HTMLInputElement) {
        hidden.value = key;
      }
      const toggle = picker.querySelector("[data-taxonomy-icon-picker-toggle]");
      if (toggle instanceof HTMLButtonElement && key) {
        toggle.innerHTML = `<img src="/static/taxonomy/${key}.svg" alt="" class="platform-admin-taxonomy-icon-picker-preview" data-taxonomy-icon-preview />`;
      }
      for (const option of picker.querySelectorAll(
        "[data-taxonomy-icon-option]",
      )) {
        option.classList.toggle("is-selected", option === iconOption);
      }
      picker.classList.remove("is-open");
      if (toggle instanceof HTMLButtonElement) {
        toggle.setAttribute("aria-expanded", "false");
      }
      const grid = picker.querySelector(".platform-admin-taxonomy-icon-grid");
      if (grid instanceof HTMLElement) {
        grid.hidden = true;
      }
      return;
    }
    return;
  }
  event.preventDefault();
  void shareLink(shareButton);
});

const refreshStreamDashboardResults = () => {
  const url = `${window.location.pathname}${window.location.search}`;
  if (window.htmx?.ajax) {
    window.htmx.ajax("GET", url, {
      target: "#stream-dashboard-results",
      select: "#stream-dashboard-results",
      swap: "outerHTML",
    });
    return;
  }
  void (async () => {
    try {
      const response = await fetch(url, {
        headers: { "HX-Request": "true" },
      });
      if (!response.ok) {
        return;
      }
      const html = await response.text();
      const doc = new DOMParser().parseFromString(html, "text/html");
      const next = doc.getElementById("stream-dashboard-results");
      const current = document.getElementById("stream-dashboard-results");
      if (next && current) {
        current.replaceWith(next);
        formatLocalDateTimes(next);
      }
    } catch (_err) {
      // keep UI responsive even if SSE refresh fails
    }
  })();
};

const streamListRoot = document.getElementById("stream-dashboard-results");
if (streamListRoot instanceof HTMLElement) {
  const orgEventsURL = streamListRoot.dataset.orgEventsUrl;
  if (orgEventsURL) {
    // Org Domain revisions (including /app mint); skip bootstrap event, refresh on bumps.
    let knownRevision = null;
    const orgListSource = new EventSource(orgEventsURL, { withCredentials: true });
    orgListSource.addEventListener("domain-revision", (event) => {
      let revision;
      try {
        const parsed = JSON.parse(String(event.data));
        revision = parsed.revision;
      } catch (_err) {
        return;
      }
      if (typeof revision !== "number" || !Number.isInteger(revision) || revision < 0) {
        return;
      }
      if (knownRevision === null) {
        knownRevision = revision;
        return;
      }
      if (revision > knownRevision) {
        knownRevision = revision;
        // The tab can change under htmx, so read the root as it is now: History
        // does not refresh, or a range being chosen would be replaced.
        const liveRoot = document.getElementById("stream-dashboard-results");
        if (liveRoot instanceof HTMLElement && liveRoot.dataset.streamListLive === "1") {
          refreshStreamDashboardResults();
        }
      }
    });
  }
}

// On the document because HTMX replaces the sidebar. Not details[name]: the browser
// would close the new category while the old sidebar is still there.
document.addEventListener(
  "toggle",
  (event) => {
    const opened = event.target;
    if (!(opened instanceof HTMLDetailsElement) || !opened.open) {
      return;
    }
    const others = opened.closest("[data-category-sidebar]")?.querySelectorAll("details[open]") ?? [];
    for (const other of others) {
      other.open = other === opened;
    }
  },
  true,
);

// HTMX replaces the open drawer by a closed one, which hides the link that had the
// focus. The trigger is visible only where the panel is a drawer.
document.addEventListener("htmx:afterSwap", (event) => {
  const drawer = event.detail.requestConfig?.elt?.closest(".nav-drawer-panel[id]");
  const trigger = drawer && document.querySelector(`.nav-drawer-trigger[popovertarget="${drawer.id}"]`);
  if (trigger?.checkVisibility()) {
    trigger.focus();
  }
});

// The language links were rendered for the address before HTMX changed it.
document.addEventListener("htmx:pushedIntoHistory", (event) => {
  for (const link of document.querySelectorAll("a[href^='/locale?']")) {
    const url = new URL(link.href);
    url.searchParams.set("next", event.detail.path);
    link.setAttribute("href", url.pathname + url.search);
  }
});
