document.addEventListener("alpine:init", function () {
  Alpine.data("appShell", function () {
    return {
      drawerOpen: false,
      profileOpen: false,
      logoutConfirmOpen: false,
      lastTrigger: null,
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
    const root = document.getElementById("toast-root");
    if (!root || !message) return;

    const isError = kind === "error";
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
      "shrink-0 min-h-8 px-2 rounded text-xs font-bold underline hover:opacity-80";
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

// Allow HTMX to swap inline validation errors (HTTP 422 / 400) across modals and CRUD forms
document.addEventListener("htmx:beforeSwap", function (event) {
  const status = event.detail && event.detail.xhr ? event.detail.xhr.status : 0;
  if (status === 422 || status === 400) {
    event.detail.shouldSwap = true;
    event.detail.isError = false;
  }
});

document.addEventListener("keydown", function (event) {
  if (event.key !== "Escape") return;
  const modalRoot = document.getElementById("modal-root");
  if (modalRoot && modalRoot.innerHTML.trim() !== "") {
    modalRoot.innerHTML = "";
    const trigger = document.querySelector("[data-modal-return-focus]");
    if (trigger) {
      trigger.removeAttribute("data-modal-return-focus");
      if (typeof trigger.focus === "function") trigger.focus();
    }
  }
});

document.addEventListener("click", function (event) {
  const closeBtn = event.target.closest("[data-close-modal]");
  if (!closeBtn) return;
  const modalRoot = document.getElementById("modal-root");
  if (modalRoot) {
    modalRoot.innerHTML = "";
  }
});

document.addEventListener("closeModal", function () {
  const modalRoot = document.getElementById("modal-root");
  if (modalRoot) {
    modalRoot.innerHTML = "";
  }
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
