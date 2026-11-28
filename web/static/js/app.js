document.addEventListener("alpine:init", function () {
  Alpine.data("appShell", function () {
    return {
      drawerOpen: false,
      profileOpen: false,
      logoutConfirmOpen: false,
      sidebarCollapsed: false,
      lastTrigger: null,
      init() {
        try {
          this.sidebarCollapsed = window.localStorage.getItem("sim_tcb_sidebar_collapsed") === "1";
        } catch (_) {}
      },
      isSidebarExpanded() {
        return !this.sidebarCollapsed;
      },
      isSidebarCollapsed() {
        return this.sidebarCollapsed;
      },
      sidebarAriaExpanded() {
        return this.sidebarCollapsed ? "false" : "true";
      },
      sidebarToggleLabel() {
        return this.sidebarCollapsed ? "Perluas menu navigasi" : "Ciutkan menu navigasi";
      },
      toggleSidebar() {
        this.sidebarCollapsed = !this.sidebarCollapsed;
        try {
          window.localStorage.setItem("sim_tcb_sidebar_collapsed", this.sidebarCollapsed ? "1" : "0");
        } catch (_) {}
      },
      openDrawer() {
        this.profileOpen = false;
        this.lastTrigger = document.activeElement;
        this.drawerOpen = true;
        this.$nextTick(() => {
          const closeBtn = document.getElementById("tablet-drawer-close");
          if (closeBtn) closeBtn.focus();
        });
      },
      closeDrawer() {
        if (!this.drawerOpen) return;
        this.drawerOpen = false;
        this.restoreFocus();
      },
      toggleProfile() {
        this.drawerOpen = false;
        this.profileOpen = !this.profileOpen;
      },
      closeProfile() {
        if (!this.profileOpen) return;
        this.profileOpen = false;
      },
      openLogoutConfirm() {
        this.profileOpen = false;
        this.drawerOpen = false;
        this.lastTrigger = document.getElementById("profile-menu-trigger");
        this.logoutConfirmOpen = true;
        this.$nextTick(() => {
          const cancelBtn = document.getElementById("logout-cancel-btn");
          if (cancelBtn) cancelBtn.focus();
        });
      },
      closeLogoutConfirm() {
        if (!this.logoutConfirmOpen) return;
        this.logoutConfirmOpen = false;
        this.restoreFocus();
      },
      closeOverlays() {
        this.closeDrawer();
        this.closeProfile();
        this.closeLogoutConfirm();
      },
      restoreFocus() {
        if (this.lastTrigger && typeof this.lastTrigger.focus === "function") {
          this.lastTrigger.focus();
        }
      },
    };
  });

  Alpine.data("passwordToggle", function () {
    return {
      visible: false,
      toggle() {
        this.visible = !this.visible;
      },
      isHidden() {
        return !this.visible;
      },
      inputType() {
        return this.visible ? "text" : "password";
      },
      buttonLabel() {
        return this.visible ? "Sembunyikan" : "Tampilkan";
      },
    };
  });

  Alpine.data("passwordConfirmFlow", function () {
    return {
      confirming: false,
      clientError: "",
      isEditing() {
        return !this.confirming;
      },
      hasClientError() {
        return this.clientError !== "";
      },
      requestConfirm() {
        this.clientError = "";
        const cur = document.getElementById("current_password");
        const next = document.getElementById("new_password");
        const conf = document.getElementById("confirm_password");
        if (!cur || !next || !conf) return;

        if (!cur.value || !next.value || !conf.value) {
          this.clientError = "Semua kolom kata sandi wajib diisi.";
          return;
        }
        if (next.value.length < 8) {
          this.clientError = "Kata sandi baru minimal 8 karakter.";
          return;
        }
        if (next.value !== conf.value) {
          this.clientError = "Konfirmasi kata sandi baru tidak cocok.";
          return;
        }
        this.confirming = true;
      },
      cancelConfirm() {
        this.confirming = false;
      },
    };
  });
});

// Notification / Popup Toast System (reusable across auth and all CRUD modules)
(function () {
  const CHECK_PATH =
    "M173.66,98.34a8,8,0,0,1,0,11.32l-56,56a8,8,0,0,1-11.32,0l-24-24a8,8,0,0,1,11.32-11.32L112,148.69l50.34-50.35A8,8,0,0,1,173.66,98.34ZM232,128A104,104,0,1,1,128,24,104.11,104.11,0,0,1,232,128Zm-16,0a88,88,0,1,0-88,88A88.1,88.1,0,0,0,216,128Z";
  const WARN_PATH =
    "M236.8,188.09,149.35,36.22h0a24.76,24.76,0,0,0-42.7,0L19.2,188.09a23.51,23.51,0,0,0,0,23.72A24.35,24.35,0,0,0,40.55,224h174.9a24.35,24.35,0,0,0,21.33-12.19A23.51,23.51,0,0,0,236.8,188.09ZM222.93,203.8a8.5,8.5,0,0,1-7.48,4.2H40.55a8.5,8.5,0,0,1-7.48-4.2,7.59,7.59,0,0,1,0-7.72L120.52,44.21a8.75,8.75,0,0,1,15,0l87.45,151.87A7.59,7.59,0,0,1,222.93,203.8ZM120,144V104a8,8,0,0,1,16,0v40a8,8,0,0,1-16,0Zm20,36a12,12,0,1,1-12-12A12,12,0,0,1,140,180Z";

  function makeIcon(isError) {
    const svgNS = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(svgNS, "svg");
    svg.setAttribute("viewBox", "0 0 256 256");
    svg.setAttribute("fill", "currentColor");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("class", "w-5 h-5 shrink-0 mt-0.5");
    const path = document.createElementNS(svgNS, "path");
    path.setAttribute("d", isError ? WARN_PATH : CHECK_PATH);
    svg.appendChild(path);
    return svg;
  }

  function showNotification(kind, message, title) {
    const isError = kind === "error";
    const modalRoot = isError && document.querySelector("[data-item-dialog][open] [data-item-toast-root]");
    const root = modalRoot || document.getElementById("toast-root");
    if (!root || !message) return;

    const heading = title || (isError ? "Gagal" : "Berhasil");

    const card = document.createElement("div");
    card.setAttribute("role", isError ? "alert" : "status");
    card.className =
      "pointer-events-auto flex items-start gap-3 rounded-lg border border-l-4 px-4 py-3 text-sm shadow-xl " +
      (isError
        ? "border-status-out-border/50 border-l-status-out-border bg-status-out-bg text-status-out-text"
        : "border-status-safe-border/50 border-l-status-safe-border bg-status-safe-bg text-status-safe-text");

    card.appendChild(makeIcon(isError));

    const body = document.createElement("div");
    body.className = "flex-1 min-w-0";
    const titleEl = document.createElement("p");
    titleEl.className = "font-bold leading-snug";
    titleEl.textContent = heading;
    const msgEl = document.createElement("p");
    msgEl.className = "mt-0.5 leading-snug";
    msgEl.textContent = message;
    body.appendChild(titleEl);
    body.appendChild(msgEl);
    card.appendChild(body);

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className =
      "shrink-0 min-h-11 min-w-11 px-2 rounded text-xs font-bold underline hover:opacity-80";
    closeBtn.setAttribute("aria-label", "Tutup notifikasi");
    closeBtn.textContent = "Tutup";
    const dismiss = function () {
      if (card.parentNode) card.parentNode.removeChild(card);
    };
    closeBtn.addEventListener("click", dismiss);
    card.appendChild(closeBtn);

    root.appendChild(card);
    setTimeout(dismiss, 4500);
  }

  window.showNotification = showNotification;

  document.addEventListener("showToast", function (event) {
    const detail = event.detail;
    if (!detail) return;
    if (typeof detail === "string") {
      showNotification("success", detail);
      return;
    }
    showNotification(detail.kind || "success", detail.message, detail.title);
  });

  document.addEventListener("DOMContentLoaded", function () {
    const flashNodes = document.querySelectorAll("[data-flash-toast]");
    flashNodes.forEach(function (node) {
      const kind = node.getAttribute("data-kind") || "success";
      const title = node.getAttribute("data-title") || "";
      const message = node.getAttribute("data-message") || "";
      if (message) {
        showNotification(kind, message, title);
      }
      node.remove();
    });
  });
})();

document.addEventListener("htmx:beforeSwap", function (event) {
  const xhr = event.detail.xhr;
  if (xhr.status === 422 || xhr.status === 400 || xhr.getResponseHeader("X-Item-Error") === "true") {
    event.detail.shouldSwap = true;
    event.detail.isError = false;
  }
});

let itemDialogTrigger = null;

document.addEventListener("htmx:configRequest", function (event) {
  if (event.detail.elt.matches("[data-item-add]")) {
    event.detail.parameters.kembali = window.location.pathname + window.location.search;
  }
});

document.addEventListener("htmx:beforeRequest", function (event) {
  const trigger = event.detail.elt;
  const activeDialog = trigger.closest("[data-item-dialog]");
  if (activeDialog) {
    activeDialog.querySelector("[data-item-network-error]").hidden = true;
  } else if (trigger.matches("[data-item-dialog-link]")) {
    itemDialogTrigger = trigger;
  }
});

document.addEventListener("htmx:afterSettle", function (event) {
  if (event.detail.target?.id === "modal-root") {
    const dialog = event.detail.target.querySelector("[data-item-dialog]");
    if (dialog && !dialog.open) {
      dialog.showModal();
      const error = dialog.querySelector("[data-item-dialog-error]");
      (error || dialog.querySelector("#item-dialog-heading")).focus();
      initStockSteppers(dialog);
    }
  }
  if (event.detail.requestConfig?.elt?.matches("[data-item-page-link]")) {
    document.getElementById("barang-table-container")?.focus();
  }
});

function showItemRequestError(event) {
  const trigger = event.detail.requestConfig?.elt || event.detail.elt;
  const dialog = trigger?.closest("[data-item-dialog]");
  if (dialog?.open) {
    const error = dialog.querySelector("[data-item-network-error]");
    error.hidden = false;
    error.focus();
    return;
  }
  if (trigger?.matches("[data-item-dialog-link], [data-item-page-link]") || trigger?.closest("#item-filters")) {
    window.showNotification("error", "Gagal memuat data barang. Coba lagi.");
  }
}

for (const eventName of ["htmx:sendError", "htmx:timeout", "htmx:responseError"]) {
  document.addEventListener(eventName, showItemRequestError);
}

function closeActiveModal() {
  const modalRoot = document.getElementById("modal-root");
  if (!modalRoot?.firstElementChild) return;

  const dialog = modalRoot.querySelector("[data-item-dialog]");
  if (dialog?.open) dialog.close();
  const trigger = dialog ? itemDialogTrigger : document.querySelector("[data-modal-return-focus]");
  modalRoot.replaceChildren();

  if (trigger?.isConnected) {
    trigger.removeAttribute("data-modal-return-focus");
    trigger.focus();
  } else if (dialog) {
    const replacement = trigger?.id ? document.getElementById(trigger.id) : null;
    const heading = document.querySelector("#main-content h1");
    if (replacement) replacement.focus();
    else if (heading) {
      heading.setAttribute("tabindex", "-1");
      heading.focus();
    }
  }
  if (dialog) itemDialogTrigger = null;
}

document.addEventListener("keydown", function (event) {
  if (event.key === "Tab") {
    const active = document.activeElement;
    const dialog = active?.closest("[data-item-dialog]");
    if (!dialog) return;

    const controls = [...dialog.querySelectorAll("a[href], button, input, select, textarea")]
      .filter(control => !control.disabled && control.tabIndex >= 0 && control.getClientRects().length > 0);
    if (!controls.length) return;

    const first = controls[0];
    const last = controls[controls.length - 1];
    if (event.shiftKey && (active === first || !controls.includes(active))) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
    return;
  }

  if (event.key === "Escape" && !document.querySelector("[data-item-dialog][open]")) {
    closeActiveModal();
  }
});

document.addEventListener("cancel", function (event) {
  if (!event.target.matches("[data-item-dialog]")) return;
  event.preventDefault();
  closeActiveModal();
}, true);

document.addEventListener("click", function (event) {
  if (event.target.closest("[data-close-modal]") || event.target.matches("[data-item-dialog]")) {
    closeActiveModal();
    return;
  }

  const button = event.target.closest("[data-stock-step]");
  if (!button) return;
  const input = button.closest("[data-stock-stepper]").querySelector("input");
  if (button.dataset.stockStep === "up") input.stepUp();
  else input.stepDown();
  updateStockStepper(input);
  if (button.disabled) input.focus();
});

document.addEventListener("closeModal", closeActiveModal);

function updateStockStepper(input) {
  const stepper = input.closest("[data-stock-stepper]");
  const stock = input.valueAsNumber || 0;
  const down = stepper.querySelector("[data-stock-step='down']");
  const up = stepper.querySelector("[data-stock-step='up']");
  down.hidden = false;
  up.hidden = false;
  down.disabled = stock <= Number(input.min);
  up.disabled = stock >= Number(input.max);
}

function initStockSteppers(root) {
  root.querySelectorAll("[data-stock-stepper] input").forEach(updateStockStepper);
}

document.addEventListener("DOMContentLoaded", function () {
  initStockSteppers(document);
});

function formatItemPriceInput(event) {
  const input = event.target;
  let amount = input.value;
  const caret = input.selectionStart;
  if (!amount || amount.length > 16) return;

  if (event.data === "." && caret === amount.length && !amount.includes(",")) {
    amount = amount.slice(0, -1) + ",";
  } else if (event.inputType === "insertFromPaste" || event.data?.length > 1) {
    if (/^\d+\.\d{1,2}$/.test(amount)) {
      amount = amount.replace(".", ",");
    } else if (amount.includes(".") && !/^\d{1,3}(\.\d{3})+(,\d{0,2})?$/.test(amount)) {
      return;
    }
  }

  if (!/^\d[\d.]*(,\d*)?$/.test(amount)) return;
  const comma = amount.indexOf(",");
  const whole = comma < 0 ? amount : amount.slice(0, comma);
  const fraction = comma < 0 ? "" : amount.slice(comma);
  const formatted = whole.replaceAll(".", "").replace(/\B(?=(\d{3})+(?!\d))/g, ".") + fraction;
  if (formatted === input.value) return;

  let charactersBeforeCaret = amount.slice(0, caret).replaceAll(".", "").length;
  let position = 0;
  while (charactersBeforeCaret > 0 && position < formatted.length) {
    if (formatted[position++] !== ".") charactersBeforeCaret--;
  }
  if (event.inputType === "deleteContentForward" && formatted[position] === ".") position++;
  input.value = formatted;
  input.setSelectionRange(position, position);
}

document.addEventListener("input", function (event) {
  if (event.target.matches("[data-stock-stepper] input")) updateStockStepper(event.target);
  if (event.target.matches("[data-item-price]") && !event.isComposing) formatItemPriceInput(event);
});

document.addEventListener("contextmenu", function (event) {
  if (event.target && event.target.closest("[data-protect-brand]")) {
    event.preventDefault();
  }
});

document.addEventListener("dragstart", function (event) {
  if (event.target && event.target.closest("[data-protect-brand]")) {
    event.preventDefault();
  }
});
