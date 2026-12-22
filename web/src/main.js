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

const syncFormataDarkMode = (theme) => {
  const isDark = theme === "dark";
  const components = document.querySelectorAll("formata-form.js-formata-form");
  for (const component of components) {
    if (isDark) {
      component.setAttribute("dark-mode", "");
    } else {
      component.removeAttribute("dark-mode");
    }
  }
};

const formataShadowOverrides = `
  [data-slot="field-legend"] {
    font-family: var(--font-sans);
  }
  [data-slot="field-description"] {
    font-family: var(--font-sans);
    color: var(--formata-muted-foreground) !important;
    font-size: 13px;
  }
  [data-slot="input"]::file-selector-button,
  [data-slot="button"] {
    background: var(--card) !important;
    color: var(--formata-primary) !important;
    border: 1px solid var(--formata-primary) !important;
    cursor: pointer;
    border-radius: 4px;
  }
  [data-slot="button"][type="submit"] {
    background: var(--formata-primary) !important;
    color: var(--primary-foreground) !important;
    border-color: var(--formata-primary) !important;
    font-family: var(--font-sans);
    font-weight: 600;
    border-radius: 4px;
    cursor: pointer;
    justify-content: flex-end;
    display: flex;
    margin-left: auto;
    width: fit-content;
  }
  [data-slot="slider-range"] {
    background: var(--formata-primary) !important;
  }
  [data-slot="slider-track"] {
    background: var(--card) !important;
  }
  [data-slot="input"],
  [data-slot="select-trigger"],
  [data-slot="select-content"],
  [data-slot="checkbox"],
  [data-slot="radio-group-item"],
  input,
  select,
  textarea {
    background: var(--card) !important;
    border-color: var(--border) !important;
    color: var(--foreground) !important;
	  font-family: var(--font-sans) !important;
  }
  [data-slot="field-legend"]:has(#root__title) {
    display: none !important;
  }
  [data-slot="field-description"]#root__description {
    display: none !important;
  }
  form.flex.flex-col.gap-4 {
    gap: 28px !important;
  }
`;

const applyFormataShadowOverrides = (component, attempt = 0) => {
  const shadowRoot = component.shadowRoot;
  if (!shadowRoot) {
    if (attempt < 10) {
      window.requestAnimationFrame(() => {
        applyFormataShadowOverrides(component, attempt + 1);
      });
    }
    return;
  }

  let style = shadowRoot.querySelector("style[data-attesta-formata-overrides]");
  if (!(style instanceof HTMLStyleElement)) {
    style = document.createElement("style");
    style.dataset.attestaFormataOverrides = "true";
    shadowRoot.appendChild(style);
  }

  style.textContent = formataShadowOverrides;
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
  syncFormataDarkMode(theme);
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
const root = document.querySelector("[data-process-id]");
const processId = root?.dataset?.processId;
const workflowKey = root?.dataset?.workflowKey;
const workflowPath =
  (root instanceof HTMLElement && root.dataset.workflowPath
    ? root.dataset.workflowPath
    : ""
  ).replace(/\/$/, "") ||
  (workflowKey ? `/my/streams/${workflowKey}` : "");
const processPageContent = document.getElementById("process-page-content");
let skipNextProcessUpdatedEvent = false;
let skipNextProcessUpdatedEventTimer = 0;

const processPageRoot = () => {
  if (root instanceof HTMLElement) {
    return root;
  }
  return document.getElementById("process-page");
};

const mineFilterCheckbox = () => {
  const page = processPageRoot();
  const toggle = page?.querySelector(".js-mine-filter");
  return toggle instanceof HTMLInputElement ? toggle : null;
};

// Preference lives on #process-page[data-mine-filter] so HTMX/SSE content
// swaps can recreate the checkbox without resetting the choice.
const mineFilterEnabled = () => {
  const page = processPageRoot();
  if (page instanceof HTMLElement) {
    if (page.dataset.mineFilter === "0") {
      return false;
    }
    if (page.dataset.mineFilter === "1") {
      return true;
    }
  }
  const toggle = mineFilterCheckbox();
  if (toggle) {
    return toggle.checked;
  }
  return true;
};

const applyMineFilterRoot = (scopeRoot = document) => {
  const scope =
    scopeRoot instanceof Element || scopeRoot instanceof Document
      ? scopeRoot
      : document;
  const on = mineFilterEnabled();
  const page = processPageRoot();
  if (page instanceof HTMLElement) {
    page.dataset.mineFilter = on ? "1" : "0";
  }
  const toggle = mineFilterCheckbox();
  if (toggle) {
    toggle.checked = on;
  }

  for (const filterRoot of scope.querySelectorAll(".js-mine-filter-root")) {
    if (!(filterRoot instanceof HTMLElement)) {
      continue;
    }
    filterRoot.classList.toggle("is-mine-filter", on);
    const hasVisible =
      !!filterRoot.querySelector('.substep[data-viewer-owned="true"]') ||
      !!filterRoot.querySelector(".substep-selected");
    filterRoot.classList.toggle("is-mine-filter-empty", on && !hasVisible);
    const empty = filterRoot.querySelector(".stream-mine-filter-empty");
    if (empty instanceof HTMLElement) {
      empty.hidden = !on || hasVisible;
    }
  }
};

const showAllFilterCheckbox = () => {
  const page = processPageRoot();
  const toggle = page?.querySelector(".js-show-all-filter");
  return toggle instanceof HTMLInputElement ? toggle : null;
};

// Preference on #process-page[data-show-all]: "1" = reveal all, "0"/absent = actionable-only.
const showAllEnabled = () => {
  const page = processPageRoot();
  if (page instanceof HTMLElement) {
    if (page.dataset.showAll === "1") {
      return true;
    }
    if (page.dataset.showAll === "0") {
      return false;
    }
  }
  const toggle = showAllFilterCheckbox();
  if (toggle) {
    return toggle.checked;
  }
  return false;
};

const applyShowAllFilterRoot = (scopeRoot = document) => {
  const scope =
    scopeRoot instanceof Element || scopeRoot instanceof Document
      ? scopeRoot
      : document;
  const showAll = showAllEnabled();
  const page = processPageRoot();
  if (page instanceof HTMLElement && showAllFilterCheckbox()) {
    page.dataset.showAll = showAll ? "1" : "0";
  }
  const toggle = showAllFilterCheckbox();
  if (toggle) {
    toggle.checked = showAll;
  }

  for (const filterRoot of scope.querySelectorAll(".js-show-all-filter-root")) {
    if (!(filterRoot instanceof HTMLElement)) {
      continue;
    }
    const actionableOnly = !showAll;
    filterRoot.classList.toggle("is-actionable-only", actionableOnly);
    const hasVisible = !!filterRoot.querySelector(
      '.substep[data-org-actionable="true"]',
    );
    filterRoot.classList.toggle(
      "is-actionable-only-empty",
      actionableOnly && !hasVisible,
    );
    const empty = filterRoot.querySelector(".stream-show-all-filter-empty");
    if (empty instanceof HTMLElement) {
      empty.hidden = !actionableOnly || hasVisible;
    }
  }
};

const syncProcessPageURL = (substepId = "") => {
  // Process-page only: do not leak ?substep= onto stream dashboard URLs.
  if (!processId) {
    return;
  }
  try {
    const url = new URL(window.location.href);
    if (substepId) {
      url.searchParams.set("substep", substepId);
    } else {
      url.searchParams.delete("substep");
    }
    url.searchParams.delete("mine");
    window.history.replaceState({}, "", url);
  } catch (_err) {}
};

const syncSelectedSubstepURL = (substepId = "") => {
  syncProcessPageURL(substepId);
};

const currentSelectedSubstep = () => {
  // Only an actually open panel counts — never resurrect a stale dataset id
  // into ?substep= (that re-opens after SSE/content refresh).
  const selectedPanel = document.querySelector(
    ".js-process-substep-panel[open]",
  );
  if (selectedPanel instanceof HTMLElement) {
    return (selectedPanel.dataset.substepId || "").trim();
  }
  return "";
};

const markSelectedSubstep = (substepId = "") => {
  const selected = substepId.trim();
  if (root instanceof HTMLElement) {
    root.dataset.selectedSubstep = selected;
  }
  for (const node of document.querySelectorAll("[data-substep-id]")) {
    if (!(node instanceof HTMLElement)) {
      continue;
    }
    const container = node.classList.contains("substep")
      ? node
      : node.closest(".substep");
    if (!(container instanceof HTMLElement)) {
      continue;
    }
    container.classList.toggle(
      "substep-selected",
      selected !== "" && node.dataset.substepId === selected,
    );
  }
  syncSelectedSubstepURL(selected);
};

const resolveAbsoluteURL = (value) => {
  try {
    return new URL(value, window.location.origin).toString();
  } catch (_err) {
    return value;
  }
};

const loadProcessContent = async (substepId = currentSelectedSubstep()) => {
  if (!processId || !workflowKey || !processPageContent) {
    return;
  }
  const params = new URLSearchParams();
  if (substepId) {
    params.set("substep", substepId);
  }
  const query = params.toString() ? `?${params.toString()}` : "";
  const url = `${workflowPath}/instance/${processId}/content${query}`;
  if (window.htmx?.ajax) {
    window.htmx.ajax("GET", url, {
      target: "#process-page-content",
      swap: "innerHTML",
    });
    return;
  }
  try {
    const response = await fetch(url);
    if (!response.ok) {
      return;
    }
    const html = await response.text();
    processPageContent.innerHTML = html;
    formatLocalDateTimes(processPageContent);
    await initializeFormataForms(processPageContent);
    markSelectedSubstep(currentSelectedSubstep());
    applyMineFilterRoot(processPageContent);
    applyShowAllFilterRoot(processPageContent);
  } catch (_err) {}
};

let substepOverrideModal;
let substepOverrideEditor;
let substepOverrideMessageHandler;

const ensureSubstepOverrideModal = () => {
  if (substepOverrideModal instanceof HTMLDialogElement) {
    return substepOverrideModal;
  }
  const dialog = document.createElement("dialog");
  dialog.className = "substep-override-modal";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.addEventListener("close", () => {
    if (substepOverrideMessageHandler) {
      window.removeEventListener("message", substepOverrideMessageHandler);
      substepOverrideMessageHandler = undefined;
    }
    dialog.innerHTML = "";
    substepOverrideEditor = undefined;
  });
  document.body.appendChild(dialog);
  substepOverrideModal = dialog;
  return dialog;
};

const closeSubstepOverrideModal = () => {
  if (substepOverrideMessageHandler) {
    window.removeEventListener("message", substepOverrideMessageHandler);
    substepOverrideMessageHandler = undefined;
  }
  if (
    substepOverrideModal instanceof HTMLDialogElement &&
    substepOverrideModal.open
  ) {
    substepOverrideModal.close();
  }
  if (substepOverrideModal instanceof HTMLDialogElement) {
    substepOverrideModal.innerHTML = "";
  }
  substepOverrideEditor = undefined;
};

const setSubstepOverrideError = (editor, message) => {
  const errorNode = editor?.querySelector(".js-substep-override-error");
  if (errorNode instanceof HTMLElement) {
    errorNode.textContent = message || "";
  }
};

const initializeSubstepOverrideEditor = (editor) => {
  if (!(editor instanceof HTMLElement)) {
    return;
  }
  substepOverrideEditor = editor;

  if (substepOverrideMessageHandler) {
    window.removeEventListener("message", substepOverrideMessageHandler);
    substepOverrideMessageHandler = undefined;
  }

  const iframe = editor.querySelector(".js-substep-override-frame");
  if (!(iframe instanceof HTMLIFrameElement)) {
    return;
  }

  const saveUrl = editor.dataset.saveUrl || "";
  if (!saveUrl) {
    setSubstepOverrideError(editor, "Save route is missing.");
    return;
  }

  let schema;
  let uiSchema;
  try {
    schema = JSON.parse(editor.dataset.schema || "{}");
    uiSchema = JSON.parse(editor.dataset.uischema || "{}");
  } catch (_err) {
    setSubstepOverrideError(editor, "Unable to load current schema.");
    return;
  }

  const builderBase = (
    editor.dataset.builderOrigin || window.location.origin
  ).replace(/\/$/, "");
  let builderOrigin = window.location.origin;
  try {
    builderOrigin = new URL(builderBase, window.location.origin).origin;
  } catch (_err) {}

  iframe.src =
    `${builderBase}/formata-arch/#/single-form` +
    `?targetOrigin=${encodeURIComponent(window.location.origin)}`;

  substepOverrideMessageHandler = async (event) => {
    if (event.origin !== builderOrigin) {
      return;
    }
    if (event.data?.type === "formata:schema-ready") {
      iframe.contentWindow?.postMessage(
        {
          type: "formata:schema-load",
          schema,
          uiSchema,
        },
        builderOrigin,
      );
      return;
    }
    if (event.data?.type !== "formata:schema-saved") {
      return;
    }
    const reason =
      typeof event.data.changeReason === "string"
        ? event.data.changeReason.trim()
        : "";
    if (!reason) {
      setSubstepOverrideError(editor, "Reason is required.");
      return;
    }
    try {
      const response = await fetch(saveUrl, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({
          schema: event.data.schema,
          uiSchema: event.data.uiSchema || {},
          changeReason: reason,
        }),
      });
      if (!response.ok) {
        const message = await response.text();
        setSubstepOverrideError(
          editor,
          message || "Failed to save local adaptation.",
        );
        return;
      }
      closeSubstepOverrideModal();
      await loadProcessContent(currentSelectedSubstep());
    } catch (_err) {
      setSubstepOverrideError(editor, "Failed to save local adaptation.");
    }
  };
  window.addEventListener("message", substepOverrideMessageHandler);
};

const openSubstepOverrideEditor = async (url) => {
  const dialog = ensureSubstepOverrideModal();
  dialog.innerHTML = '<div class="substep-override-loading">Loading...</div>';
  if (!dialog.open) {
    dialog.showModal();
  }
  try {
    const response = await fetch(url, { headers: { Accept: "text/html" } });
    const html = await response.text();
    if (!response.ok) {
      dialog.innerHTML =
        '<div class="substep-override-editor"><button type="button" class="btn btn-secondary js-close-substep-override">Close</button><div class="error">Unable to open editor.</div></div>';
      return;
    }
    dialog.innerHTML = html;
    initializeSubstepOverrideEditor(
      dialog.querySelector(".js-substep-override-editor"),
    );
  } catch (_err) {
    dialog.innerHTML =
      '<div class="substep-override-editor"><button type="button" class="btn btn-secondary js-close-substep-override">Close</button><div class="error">Unable to open editor.</div></div>';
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

const triggerDownload = (button) => {
  if (!(button instanceof HTMLButtonElement)) {
    return;
  }
  const rawURL = button.dataset.downloadUrl;
  if (!rawURL) {
    return;
  }
  const absoluteURL = resolveAbsoluteURL(rawURL);
  const link = document.createElement("a");
  link.href = absoluteURL;
  link.download = "";
  link.style.display = "none";
  document.body.appendChild(link);
  link.click();
  link.remove();
};

const updateAttachmentCarousel = (carousel, nextIndex) => {
  if (!(carousel instanceof HTMLElement)) {
    return;
  }
  const slides = Array.from(carousel.querySelectorAll("[data-carousel-slide]"));
  if (slides.length === 0) {
    return;
  }
  const maxIndex = slides.length - 1;
  const safeIndex = Math.min(Math.max(nextIndex, 0), maxIndex);
  const currentIndex =
    Number.parseInt(carousel.dataset.carouselIndex || "0", 10) || 0;
  const currentSlide = slides[currentIndex];
  const nextSlide = slides[safeIndex];
  const prefersReducedMotion = window.matchMedia?.(
    "(prefers-reduced-motion: reduce)",
  )?.matches;

  if (
    currentSlide instanceof HTMLElement &&
    nextSlide instanceof HTMLElement &&
    currentIndex !== safeIndex &&
    !prefersReducedMotion
  ) {
    const direction = safeIndex > currentIndex ? 1 : -1;
    nextSlide.hidden = false;
    currentSlide.animate(
      [
        { opacity: 1, transform: "translateX(0)" },
        { opacity: 0, transform: `translateX(${direction * -18}px)` },
      ],
      { duration: 220, easing: "ease" },
    );
    nextSlide.animate(
      [
        { opacity: 0, transform: `translateX(${direction * 18}px)` },
        { opacity: 1, transform: "translateX(0)" },
      ],
      { duration: 220, easing: "ease" },
    );
  }

  slides.forEach((slide, index) => {
    if (!(slide instanceof HTMLElement)) {
      return;
    }
    slide.hidden = index !== safeIndex;
  });

  const dots = Array.from(carousel.querySelectorAll("[data-carousel-dot]"));
  dots.forEach((dot, index) => {
    if (!(dot instanceof HTMLButtonElement)) {
      return;
    }
    const active = index === safeIndex;
    if (active) {
      dot.setAttribute("aria-current", "true");
    } else {
      dot.removeAttribute("aria-current");
    }
  });
  const prevButton = carousel.querySelector("[data-carousel-prev]");
  if (prevButton instanceof HTMLButtonElement) {
    prevButton.disabled = safeIndex === 0;
  }
  const nextButton = carousel.querySelector("[data-carousel-next]");
  if (nextButton instanceof HTMLButtonElement) {
    nextButton.disabled = safeIndex === maxIndex;
  }
  carousel.dataset.carouselIndex = String(safeIndex);
};

const clearAttachmentSwipe = (carousel) => {
  if (!(carousel instanceof HTMLElement)) {
    return;
  }
  delete carousel.dataset.touchStartX;
  delete carousel.dataset.touchStartY;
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

const copyFeedbackTimers = new WeakMap();

const showCopyFeedback = (button) => {
  const defaultIcon = button.querySelector("[data-copy-icon-default]");
  const doneIcon = button.querySelector("[data-copy-icon-done]");
  const previousTimer = copyFeedbackTimers.get(button);
  if (previousTimer) {
    window.clearTimeout(previousTimer);
  }

  if (defaultIcon && doneIcon) {
    defaultIcon.classList.add("icon-hidden");
    doneIcon.classList.remove("icon-hidden");
    const timer = window.setTimeout(() => {
      defaultIcon.classList.remove("icon-hidden");
      doneIcon.classList.add("icon-hidden");
      copyFeedbackTimers.delete(button);
    }, 1200);
    copyFeedbackTimers.set(button, timer);
    return;
  }

  const originalText = button.textContent || "Copy";
  button.textContent = "Copied";
  const timer = window.setTimeout(() => {
    button.textContent = originalText;
    copyFeedbackTimers.delete(button);
  }, 1200);
  copyFeedbackTimers.set(button, timer);
};

const copyTextValue = async (button) => {
  if (!(button instanceof HTMLButtonElement)) {
    return;
  }
  const value = button.dataset.copyText || "";
  if (!value) {
    return;
  }
  const label = button.dataset.copyLabel || "value";
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      showCopyFeedback(button);
      return;
    } catch (_err) {}
  }
  window.prompt(`Copy ${label}:`, value);
};

const parseJsonAttribute = (value) => {
  if (!value) {
    return undefined;
  }
  try {
    return JSON.parse(value);
  } catch (_err) {
    return undefined;
  }
};

const normalizeFormataSchema = (schema) => {
  if (!schema || typeof schema !== "object" || Array.isArray(schema)) {
    return undefined;
  }
  const normalized = { ...schema };
  if (!normalized.type) {
    normalized.type = "object";
  }
  if (
    normalized.type === "object" &&
    (!normalized.properties || typeof normalized.properties !== "object")
  ) {
    normalized.properties = {};
  }
  if (normalized.required && !Array.isArray(normalized.required)) {
    delete normalized.required;
  }
  return normalized;
};

const normalizeUiOptions = (options) => {
  if (!options || typeof options !== "object" || Array.isArray(options)) {
    return {};
  }
  return { ...options };
};

const normalizeFieldUiSchema = (fieldUi) => {
  if (!fieldUi || typeof fieldUi !== "object" || Array.isArray(fieldUi)) {
    return {};
  }
  const normalized = { ...fieldUi };
  const options = normalizeUiOptions(normalized["ui:options"]);
  const description = normalized["ui:description"];
  const help = normalized["ui:help"];
  if (
    typeof description === "string" &&
    description.trim() !== "" &&
    typeof options.description !== "string"
  ) {
    options.description = description;
  }
  if (
    typeof help === "string" &&
    help.trim() !== "" &&
    typeof options.help !== "string"
  ) {
    options.help = help;
  }
  if (Object.keys(options).length > 0) {
    normalized["ui:options"] = options;
  } else {
    delete normalized["ui:options"];
  }
  delete normalized["ui:description"];
  delete normalized["ui:help"];
  const widget = normalized["ui:widget"];
  if (widget) {
    const components = { ...(normalized["ui:components"] ?? {}) };
    if (widget === "textarea") {
      components.textWidget = components.textWidget ?? "textareaWidget";
    } else if (widget === "file") {
      components.stringField = components.stringField ?? "fileField";
    } else if (widget === "range") {
      components.numberWidget = components.numberWidget ?? "rangeWidget";
    }
    normalized["ui:components"] = components;
    delete normalized["ui:widget"];
  }
  return normalized;
};

const normalizeFormataUiSchema = (uiSchema) => {
  if (!uiSchema || typeof uiSchema !== "object" || Array.isArray(uiSchema)) {
    return {};
  }
  const source =
    uiSchema.properties && typeof uiSchema.properties === "object"
      ? uiSchema.properties
      : uiSchema;
  const normalized = {};
  const rootOptions = normalizeUiOptions(uiSchema["ui:options"]);
  if (Array.isArray(uiSchema["ui:order"])) {
    rootOptions.order = uiSchema["ui:order"];
  }
  if (Object.keys(rootOptions).length > 0) {
    normalized["ui:options"] = rootOptions;
  }
  for (const [key, value] of Object.entries(uiSchema)) {
    if (key === "ui:options" || key === "ui:order" || key === "properties") {
      continue;
    }
    if (key.startsWith("ui:")) {
      normalized[key] = value;
    }
  }
  for (const [key, value] of Object.entries(source)) {
    if (key !== "properties" && !key.startsWith("ui:")) {
      normalized[key] = normalizeFieldUiSchema(value);
    }
  }
  return normalized;
};

const fileToDataURL = (file) =>
  new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.addEventListener("load", () => resolve(reader.result), {
      once: true,
    });
    reader.addEventListener(
      "error",
      () => reject(new Error("failed to read file")),
      { once: true },
    );
    reader.readAsDataURL(file);
  });

const serializeFormataValue = async (value) => {
  if (value instanceof File) {
    try {
      const dataURL = await fileToDataURL(value);
      if (typeof dataURL === "string" && dataURL.startsWith("data:")) {
        return dataURL;
      }
    } catch (_err) {}
    return "";
  }
  if (Array.isArray(value)) {
    const normalized = [];
    for (const entry of value) {
      normalized.push(await serializeFormataValue(entry));
    }
    return normalized;
  }
  if (value && typeof value === "object") {
    const normalized = {};
    for (const [key, entry] of Object.entries(value)) {
      normalized[key] = await serializeFormataValue(entry);
    }
    return normalized;
  }
  return value;
};

const formDataToObject = async (formData) => {
  const result = {};
  for (const [key, value] of formData.entries()) {
    const normalizedValue = await serializeFormataValue(value);
    if (Object.prototype.hasOwnProperty.call(result, key)) {
      if (Array.isArray(result[key])) {
        result[key].push(normalizedValue);
      } else {
        result[key] = [result[key], normalizedValue];
      }
    } else {
      result[key] = normalizedValue;
    }
  }
  return result;
};

const readFormataComponentValue = (component) => {
  if (typeof component?.getValue !== "function") {
    return {};
  }
  const value = component.getValue();
  if (value && typeof value === "object" && !Array.isArray(value)) {
    return value;
  }
  return {};
};

const extractFormataSubmitPayload = async (componentEvent, component) => {
  const detail =
    componentEvent instanceof CustomEvent ? componentEvent.detail : undefined;
  if (detail instanceof FormData) {
    return await formDataToObject(detail);
  }
  if (
    detail &&
    typeof detail === "object" &&
    detail.formData instanceof FormData
  ) {
    return await formDataToObject(detail.formData);
  }
  if (detail && typeof detail === "object" && !Array.isArray(detail)) {
    return await serializeFormataValue(detail);
  }
  return await serializeFormataValue(readFormataComponentValue(component));
};

let formataReadyPromise;
const formataScriptURLs = [
  "https://cdn.jsdelivr.net/gh/CLOSERPROJECT/formata@main/dist/formata-web-component.umd.js",
  "https://closerproject.github.io/formata-arch/formata-web-component.umd.js",
];

const waitForFormataDefinition = (timeoutMs) => {
  if (customElements.get("formata-form")) {
    return Promise.resolve(true);
  }
  return Promise.race([
    customElements.whenDefined("formata-form").then(() => true),
    new Promise((resolve) => setTimeout(() => resolve(false), timeoutMs)),
  ]);
};

const loadExternalScript = (url) =>
  new Promise((resolve) => {
    const existing = document.querySelector(
      `script[data-formata-src="${url}"]`,
    );
    if (existing) {
      resolve(true);
      return;
    }
    const script = document.createElement("script");
    script.src = url;
    script.defer = true;
    script.dataset.formataSrc = url;
    script.addEventListener("load", () => resolve(true), { once: true });
    script.addEventListener("error", () => resolve(false), { once: true });
    document.head.appendChild(script);
  });

const ensureFormataLoaded = async () => {
  if (customElements.get("formata-form")) {
    return true;
  }
  for (const url of formataScriptURLs) {
    const loaded = await loadExternalScript(url);
    if (!loaded) {
      continue;
    }
    const ready = await waitForFormataDefinition(2500);
    if (ready) {
      return true;
    }
  }
  return false;
};

const waitForFormata = async () => {
  if (customElements.get("formata-form")) {
    return true;
  }
  if (!formataReadyPromise) {
    formataReadyPromise = ensureFormataLoaded();
  }
  return await Promise.race([
    formataReadyPromise,
    new Promise((resolve) => setTimeout(() => resolve(false), 5000)),
  ]);
};

const syncFormataValue = (component, hiddenInput) => {
  hiddenInput.value = JSON.stringify(readFormataComponentValue(component));
};

const pendingActiveRoleSubmits = new WeakMap();

const activeRoleInputForForm = (form) => {
  const input = form.querySelector("input[data-active-role-input]");
  return input instanceof HTMLInputElement ? input : null;
};

const activeRoleDialogForForm = (form) => {
  const dialogID = (form.dataset.activeRoleDialog || "").trim();
  if (!dialogID) {
    return null;
  }
  const dialog = document.getElementById(dialogID);
  return dialog instanceof HTMLDialogElement ? dialog : null;
};

const requestActiveRoleChoice = (form, onSelected) => {
  const roleInput = activeRoleInputForForm(form);
  if (!roleInput || roleInput.value.trim()) {
    return false;
  }
  const dialog = activeRoleDialogForForm(form);
  if (!dialog) {
    return false;
  }
  const error = dialog.querySelector("[data-active-role-error]");
  if (error instanceof HTMLElement) {
    error.hidden = true;
  }
  pendingActiveRoleSubmits.set(dialog, onSelected);
  if (typeof dialog.showModal === "function") {
    dialog.showModal();
  } else {
    dialog.setAttribute("open", "");
  }
  const checked = dialog.querySelector(
    "input[data-active-role-option]:checked",
  );
  if (checked instanceof HTMLInputElement) {
    checked.focus();
  } else {
    const firstOption = dialog.querySelector("input[data-active-role-option]");
    if (firstOption instanceof HTMLInputElement) {
      firstOption.focus();
    }
  }
  return true;
};

const submitFormataPayload = (form, hiddenInput, payload) => {
  const roleInput = activeRoleInputForForm(form);
  if (
    roleInput &&
    !roleInput.value.trim() &&
    requestActiveRoleChoice(form, () => {
      if (!submitFormataPayload(form, hiddenInput, payload)) {
        form.dataset.formataSubmitState = "idle";
      }
    })
  ) {
    return true;
  }

  const state = form.dataset.formataSubmitState || "idle";
  if (state !== "idle") {
    return false;
  }
  const serialized = JSON.stringify(payload ?? {});
  hiddenInput.value = serialized;
  form.dataset.formataSubmitState = "inflight";

  const url =
    form.dataset.formataPost ||
    form.getAttribute("hx-post") ||
    form.getAttribute("action");
  const target = form.dataset.formataTarget || "#process-page-content";
  const htmxApi = window.htmx;
  if (
    url &&
    htmxApi &&
    typeof htmxApi.ajax === "function" &&
    document.querySelector(target)
  ) {
    if (target === "#process-page-content") {
      skipNextProcessUpdatedEvent = true;
      window.clearTimeout(skipNextProcessUpdatedEventTimer);
      skipNextProcessUpdatedEventTimer = window.setTimeout(() => {
        skipNextProcessUpdatedEvent = false;
      }, 2000);
    }
    const values = { value: serialized };
    if (roleInput && roleInput.value.trim()) {
      values.activeRole = roleInput.value.trim();
    }
    htmxApi.ajax("POST", url, {
      source: form,
      target,
      swap: "innerHTML",
      values,
    });
    return true;
  }
  if (!url) {
    form.dataset.formataSubmitState = "idle";
    return false;
  }
  HTMLFormElement.prototype.submit.call(form);
  return true;
};

const initializeFormataForms = async (container = document) => {
  const hosts = container.querySelectorAll(".js-formata-host");
  if (hosts.length === 0) {
    return;
  }
  const formataReady = await waitForFormata();
  if (!formataReady) {
    return;
  }
  for (const host of hosts) {
    if (host.dataset.formataReady === "true") {
      continue;
    }
    host.dataset.formataReady = "true";

    const rawSchema = parseJsonAttribute(
      host.getAttribute("data-formata-schema"),
    );
    const schema = normalizeFormataSchema(rawSchema);
    const rawUiSchema = parseJsonAttribute(
      host.getAttribute("data-formata-uischema"),
    );
    const uiSchema = normalizeFormataUiSchema(rawUiSchema);
    if (!schema) {
      continue;
    }

    const component = document.createElement("formata-form");
    component.className = "js-formata-form";
    if (host.dataset.formataDisabled !== "true") {
      component.setAttribute("prevent-page-reload", "");
    }
    if (document.documentElement.dataset.theme === "dark") {
      component.setAttribute("dark-mode", "");
    }
    if (host.dataset.formataDisabled === "true") {
      component.setAttribute("disabled", "");
    }
    component.schema = schema;
    component.uiSchema = uiSchema;
    host.appendChild(component);
    applyFormataShadowOverrides(component);

    const form = component.closest("form");
    if (!form) {
      continue;
    }
    const hiddenInput = form.querySelector(".js-formata-value");
    if (!(hiddenInput instanceof HTMLInputElement)) {
      continue;
    }

    const sync = () => syncFormataValue(component, hiddenInput);
    sync();
    component.addEventListener("formata:change", sync);
    component.addEventListener("submit", async (componentEvent) => {
      componentEvent.preventDefault?.();
      componentEvent.stopPropagation?.();
      const state = form.dataset.formataSubmitState || "idle";
      if (state !== "idle" || host.dataset.formataDisabled === "true") {
        return;
      }
      let payload = {};
      try {
        payload = await extractFormataSubmitPayload(componentEvent, component);
      } catch (_err) {
        payload = await serializeFormataValue(
          readFormataComponentValue(component),
        );
      }
      if (!submitFormataPayload(form, hiddenInput, payload)) {
        form.dataset.formataSubmitState = "idle";
      }
    });
    form.addEventListener("submit", async (submitEvent) => {
      submitEvent.preventDefault();
      if (submitEvent.target === component) {
        return;
      }
      const state = form.dataset.formataSubmitState || "idle";
      if (state !== "idle" || host.dataset.formataDisabled === "true") {
        return;
      }
      let payload = {};
      try {
        payload = await serializeFormataValue(
          readFormataComponentValue(component),
        );
      } catch (_err) {
        payload = readFormataComponentValue(component);
      }
      if (!submitFormataPayload(form, hiddenInput, payload)) {
        form.dataset.formataSubmitState = "idle";
      }
    });

    form.addEventListener("htmx:afterRequest", () => {
      delete form.dataset.formataSubmitState;
    });
    form.addEventListener("htmx:responseError", () => {
      delete form.dataset.formataSubmitState;
    });
  }
};

document.body.addEventListener("change", (event) => {
  const target = event.target;
  if (!(target instanceof HTMLInputElement) || !processId) {
    return;
  }
  const page = processPageRoot();
  if (target.classList.contains("js-mine-filter")) {
    if (page instanceof HTMLElement) {
      page.dataset.mineFilter = target.checked ? "1" : "0";
    }
    applyMineFilterRoot(document);
    return;
  }
  if (target.classList.contains("js-show-all-filter")) {
    if (page instanceof HTMLElement) {
      page.dataset.showAll = target.checked ? "1" : "0";
    }
    applyShowAllFilterRoot(document);
  }
});

const liveUpdatesEnabled =
  root instanceof HTMLElement ? root.dataset.liveUpdates !== "0" : true;
if (processId && workflowKey && processPageContent && liveUpdatesEnabled) {
  const source = new EventSource(
    `${workflowPath}/events?workflow=${workflowKey}&processId=${processId}`,
  );
  source.addEventListener("process-updated", () => {
    if (skipNextProcessUpdatedEvent) {
      skipNextProcessUpdatedEvent = false;
      window.clearTimeout(skipNextProcessUpdatedEventTimer);
      return;
    }
    void loadProcessContent();
  });
}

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

function syncStartStreamSubmit(dialog) {
  if (!(dialog instanceof HTMLElement)) {
    return;
  }
  const input = dialog.querySelector("[data-start-stream-name]");
  const submit = dialog.querySelector("[data-start-stream-submit]");
  if (!(input instanceof HTMLInputElement) || !(submit instanceof HTMLButtonElement)) {
    return;
  }
  submit.disabled = input.value.trim() === "";
}

function handleStartStreamNameChange(event) {
  const target = event.target;
  if (!(target instanceof HTMLInputElement) || !target.hasAttribute("data-start-stream-name")) {
    return;
  }
  const dialog = target.closest("[data-start-stream-instance]");
  syncStartStreamSubmit(dialog);
}

document.addEventListener("input", handleStartStreamNameChange);
document.addEventListener("change", handleStartStreamNameChange);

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
  void initializeFormataForms(document);
  markSelectedSubstep(currentSelectedSubstep());
  applyMineFilterRoot(document);
  applyShowAllFilterRoot(document);
  // Do not focus into forms on load — focusing a control inside <details>
  // can force the accordion open.
  promoteToasts(document);
  initRolePickers(document);
  openAutoOpenDialogs(document);
});

document.addEventListener("click", (event) => {
  const target = event.target;
  if (!(target instanceof Element)) {
    return;
  }
  const openDropdowns = document.querySelectorAll(
    ".account-menu[open], .stream-card-menu[open]",
  );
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
  if (event.target && event.target.id === "process-page-content") {
    void initializeFormataForms(event.target);
    // Sync from panels the server actually opened — never resurrect a stale
    // data-selected-substep on #process-page (outside the swapped partial).
    const openPanel = event.target.querySelector(
      ".js-process-substep-panel[open]",
    );
    const openId =
      openPanel instanceof HTMLElement
        ? (openPanel.dataset.substepId || "").trim()
        : "";
    markSelectedSubstep(openId);
    applyMineFilterRoot(event.target);
    applyShowAllFilterRoot(event.target);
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

document.body.addEventListener("toggle", (event) => {
  const target = event.target;
  if (!(target instanceof HTMLDetailsElement)) {
    return;
  }
  if (!target.classList.contains("js-process-substep-panel")) {
    return;
  }
  const substepID = (target.dataset.substepId || "").trim();
  if (!substepID) {
    return;
  }
  if (target.open) {
    for (const panel of document.querySelectorAll(
      ".js-process-substep-panel",
    )) {
      if (!(panel instanceof HTMLDetailsElement) || panel === target) {
        continue;
      }
      panel.open = false;
    }
    markSelectedSubstep(substepID);
    return;
  }
  markSelectedSubstep("");
});

document.body.addEventListener("click", (event) => {
  const target = event.target;
  if (!(target instanceof Element)) {
    return;
  }
  const cancelActiveRoleButton = target.closest(".js-cancel-active-role");
  if (cancelActiveRoleButton instanceof HTMLButtonElement) {
    event.preventDefault();
    const dialog = cancelActiveRoleButton.closest(".js-active-role-dialog");
    if (dialog instanceof HTMLDialogElement) {
      pendingActiveRoleSubmits.delete(dialog);
      dialog.close();
    }
    return;
  }
  const confirmActiveRoleButton = target.closest(".js-confirm-active-role");
  if (confirmActiveRoleButton instanceof HTMLButtonElement) {
    event.preventDefault();
    const dialog = confirmActiveRoleButton.closest(".js-active-role-dialog");
    if (!(dialog instanceof HTMLDialogElement)) {
      return;
    }
    const selected = dialog.querySelector(
      "input[data-active-role-option]:checked",
    );
    const error = dialog.querySelector("[data-active-role-error]");
    if (!(selected instanceof HTMLInputElement)) {
      if (error instanceof HTMLElement) {
        error.hidden = false;
      }
      return;
    }
    const formID = (dialog.dataset.activeRoleForm || "").trim();
    const form = formID ? document.getElementById(formID) : null;
    const roleInput =
      form instanceof HTMLFormElement ? activeRoleInputForForm(form) : null;
    if (!roleInput) {
      pendingActiveRoleSubmits.delete(dialog);
      dialog.close();
      return;
    }
    roleInput.value = selected.value;
    const submit = pendingActiveRoleSubmits.get(dialog);
    pendingActiveRoleSubmits.delete(dialog);
    dialog.close();
    submit?.();
    return;
  }
  const closeOverrideButton = target.closest(".js-close-substep-override");
  if (closeOverrideButton instanceof HTMLButtonElement) {
    event.preventDefault();
    closeSubstepOverrideModal();
    return;
  }
  const overrideButton = target.closest(".js-open-substep-override");
  if (overrideButton instanceof HTMLButtonElement) {
    event.preventDefault();
    const url = overrideButton.dataset.overrideUrl || "";
    if (url) {
      void openSubstepOverrideEditor(url);
    }
    return;
  }
  const prevCarouselButton = target.closest("[data-carousel-prev]");
  if (prevCarouselButton instanceof HTMLButtonElement) {
    event.preventDefault();
    const carousel = prevCarouselButton.closest(".js-attachment-carousel");
    if (carousel instanceof HTMLElement) {
      const current =
        Number.parseInt(carousel.dataset.carouselIndex || "0", 10) || 0;
      updateAttachmentCarousel(carousel, current - 1);
    }
    return;
  }
  const nextCarouselButton = target.closest("[data-carousel-next]");
  if (nextCarouselButton instanceof HTMLButtonElement) {
    event.preventDefault();
    const carousel = nextCarouselButton.closest(".js-attachment-carousel");
    if (carousel instanceof HTMLElement) {
      const current =
        Number.parseInt(carousel.dataset.carouselIndex || "0", 10) || 0;
      updateAttachmentCarousel(carousel, current + 1);
    }
    return;
  }
  const dotButton = target.closest("[data-carousel-dot]");
  if (dotButton instanceof HTMLButtonElement) {
    event.preventDefault();
    const carousel = dotButton.closest(".js-attachment-carousel");
    if (carousel instanceof HTMLElement) {
      const index =
        Number.parseInt(dotButton.dataset.carouselDot || "0", 10) || 0;
      updateAttachmentCarousel(carousel, index);
    }
    return;
  }
  const downloadButton = target.closest(".js-download-link");
  if (downloadButton instanceof HTMLButtonElement) {
    event.preventDefault();
    triggerDownload(downloadButton);
    return;
  }
  const copyLinkButton = target.closest(".js-copy-link");
  if (copyLinkButton instanceof HTMLButtonElement) {
    event.preventDefault();
    void copyLinkValue(copyLinkButton);
    return;
  }
  const copyButton = target.closest(".js-copy-text");
  if (copyButton instanceof HTMLButtonElement) {
    event.preventDefault();
    void copyTextValue(copyButton);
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

document.body.addEventListener(
  "touchstart",
  (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const swipeSurface = target.closest("[data-carousel-swipe]");
    if (!(swipeSurface instanceof HTMLElement)) {
      return;
    }
    const carousel = swipeSurface.closest(".js-attachment-carousel");
    if (!(carousel instanceof HTMLElement)) {
      return;
    }
    const touch = event.touches?.[0];
    if (!touch) {
      return;
    }
    carousel.dataset.touchStartX = String(touch.clientX);
    carousel.dataset.touchStartY = String(touch.clientY);
  },
  { passive: true },
);

document.body.addEventListener(
  "touchcancel",
  (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const carousel = target.closest(".js-attachment-carousel");
    if (!(carousel instanceof HTMLElement)) {
      return;
    }
    clearAttachmentSwipe(carousel);
  },
  { passive: true },
);

document.body.addEventListener(
  "touchend",
  (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const swipeSurface = target.closest("[data-carousel-swipe]");
    if (!(swipeSurface instanceof HTMLElement)) {
      return;
    }
    const carousel = swipeSurface.closest(".js-attachment-carousel");
    if (!(carousel instanceof HTMLElement)) {
      return;
    }
    const startX = Number.parseFloat(carousel.dataset.touchStartX || "");
    const startY = Number.parseFloat(carousel.dataset.touchStartY || "");
    clearAttachmentSwipe(carousel);
    if (!Number.isFinite(startX) || !Number.isFinite(startY)) {
      return;
    }
    const touch = event.changedTouches?.[0];
    if (!touch) {
      return;
    }
    const deltaX = touch.clientX - startX;
    const deltaY = touch.clientY - startY;
    if (Math.abs(deltaX) < 40 || Math.abs(deltaX) <= Math.abs(deltaY)) {
      return;
    }
    const current =
      Number.parseInt(carousel.dataset.carouselIndex || "0", 10) || 0;
    updateAttachmentCarousel(carousel, deltaX < 0 ? current + 1 : current - 1);
  },
  { passive: true },
);

const deptRoot = document.querySelector("[data-dept-role]");
if (deptRoot) {
  const role = deptRoot.dataset.deptRole;
  const deptWorkflowKey = deptRoot.dataset.workflowKey;
  const dashboard = document.getElementById("dept-dashboard");
  if (role && deptWorkflowKey && dashboard) {
    const source = new EventSource(
      `/my/streams/${deptWorkflowKey}/events?workflow=${deptWorkflowKey}&role=${role}`,
    );
    source.addEventListener("role-updated", async () => {
      try {
        const response = await fetch(
          `/my/streams/${deptWorkflowKey}/backoffice/${role}/partial`,
        );
        if (!response.ok) {
          return;
        }
        const html = await response.text();
        dashboard.innerHTML = html;
        formatLocalDateTimes(dashboard);
      } catch (err) {
        // keep UI responsive even if SSE fails
      }
    });
  }
}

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
  const listWorkflowKey = streamListRoot.dataset.workflowKey;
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
  } else if (listWorkflowKey && streamListRoot.dataset.streamListLive === "1") {
    const listPath = (
      streamListRoot.dataset.workflowPath || `/my/streams/${listWorkflowKey}`
    ).replace(/\/$/, "");
    const listSource = new EventSource(
      `${listPath}/events?workflow=${encodeURIComponent(listWorkflowKey)}&list=1`,
    );
    listSource.addEventListener("list-updated", () => {
      refreshStreamDashboardResults();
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

const initMyHomeCategoryDrawer = () => {
  const panel = document.getElementById("my-home-category-sidebar");
  if (!(panel instanceof HTMLElement) || typeof panel.hidePopover !== "function") {
    return;
  }

  const closeIfOpen = () => {
    if (panel.matches(":popover-open")) {
      panel.hidePopover();
    }
  };

  panel.addEventListener("click", (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    const leaf = target.closest("a.category-sidebar-subcategory[href^='#']");
    if (leaf instanceof HTMLElement && panel.contains(leaf)) {
      closeIfOpen();
    }
  });

  window.addEventListener(
    "scroll",
    () => {
      closeIfOpen();
    },
    { passive: true },
  );
};

initMyHomeCategoryDrawer();
