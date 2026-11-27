document.addEventListener("alpine:init", function () {
  Alpine.data("appShell", function () {
    return {
      drawerOpen: false,
      profileOpen: false,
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
      closeOverlays() {
        this.closeDrawer();
        this.closeProfile();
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

  Alpine.data("toastManager", function () {
    return {
      toasts: [],
      nextId: 1,
      init() {
        window.addEventListener("showToast", (event) => {
          this.add(event.detail);
        });
      },
      add(detail) {
        if (!detail || !detail.message) return;
        const id = this.nextId++;
        const kind = detail.kind === "error" ? "error" : "success";
        this.toasts.push({ id, message: detail.message, kind });
        setTimeout(() => {
          this.removeById(id);
        }, 4000);
      },
      removeById(id) {
        this.toasts = this.toasts.filter((t) => t.id !== id);
      },
      dismissCurrent() {
        if (this.toast && this.toast.id) {
          this.removeById(this.toast.id);
        }
      },
      isError() {
        return this.toast && this.toast.kind === "error";
      },
      toastClass() {
        if (this.toast && this.toast.kind === "error") {
          return "border-status-out-border bg-status-out-bg text-status-out-text";
        }
        return "border-status-safe-border bg-status-safe-bg text-status-safe-text";
      },
    };
  });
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
