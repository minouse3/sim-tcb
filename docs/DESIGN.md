# UI/UX Design System and Screen Specifications

**Product:** Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang  
**Organization:** Toko Alat-Alat Listrik Cahaya Baru  
**Related Documents:** [README.md](../README.md) | [PRD.md](PRD.md) | [ARCHITECTURE.md](ARCHITECTURE.md) | [DATABASE.md](DATABASE.md) | [ROADMAP.md](ROADMAP.md) | [TASKS.md](TASKS.md) | [AGENTS.md](../AGENTS.md)

---

## 1. Design Principles and Dials

This interface is an operational inventory tool for **Toko Alat-Alat Listrik Cahaya Baru**, designed to be used daily at a retail counter and on a mobile phone between store shelves by users of any age or technical background.

### Visual Dials
| Dial | Setting | Application |
| :--- | :--- | :--- |
| **ENERGY** | `1` (Calm, Operational) | High legibility under bright store lighting; clear visual hierarchy without visual noise or marketing flair |
| **RHYTHM** | `2` (Structured with Functional Contrast) | Consistent operational shell paired with distinct compositions per job: KPI strip + priority table on Dashboard, search toolbar + dense editable list on Stock, checklist + sticky total bar on DSS Restock, tabbed summary on Reports |
| **MOTION** | `1` (Functional Feedback Only) | Instant hover/active states and subtle 150ms modal/drawer transitions; zero decorative loops, pulses, or entrance choreography; full `prefers-reduced-motion` compliance |

### Interface Copy Discipline
- **No unnecessary explanations on screen:** Do not add instructional paragraphs, help banners, formula footnotes, or onboarding descriptions to pages. Use clear field labels, column headers, and direct button verbs (`Tambah Barang`, `Ubah Stok`, `Simpan Rencana`, `Cetak PDF`, `Ekspor Excel`).
- **No decorative badges or emojis:** Badges exist only to mark real stock status (`Aman`, `Menipis`, `Habis`), restock plan status (`Draf`, `Dipesan`, `Selesai`), or procurement channel (`Sales Pemasok`, `Grosir/Distributor`, `Marketplace`).
- **One primary action per screen:** Reserve the primary blue button for the single main task on each page.

---

## 2. Color System (WCAG AA Verified)

Light workspace surfaces with a dark navy-slate navigation rail provide strong figure-ground separation between navigation and operational data. Every pairing below is verified against WCAG 2.1 AA (minimum 4.5:1 for normal text, 3:1 for non-text UI boundaries).

### 2.1 Core Surfaces and Text
| Token | Hex | Pairing Checked | Verified Ratio | Usage |
| :--- | :--- | :--- | :--- | :--- |
| `--nav-bg` | `#162436` | Sidebar shell | Base | Fixed desktop sidebar and mobile drawer |
| `--nav-text` | `#F1F5F9` | `#F1F5F9` on `#162436` | `14.31:1` | Sidebar menu items and store title |
| `--nav-muted` | `#CBD5E1` | `#CBD5E1` on `#162436` | `10.56:1` | Sidebar role footer and subtitle |
| `--canvas` | `#F4F6F8` | Workspace background | Base | Main content canvas |
| `--surface` | `#FFFFFF` | Cards, tables, modals | Base | Data containers and forms |
| `--surface-subtle` | `#F8FAFC` | Table header / zebra hover | Base | Subtle row separation |
| `--text-primary` | `#0F172A` | `#0F172A` on `#FFFFFF` / `#F4F6F8` | `17.85:1` / `16.48:1` | Headings, table data, input values |
| `--text-secondary` | `#475569` | `#475569` on `#FFFFFF` / `#F4F6F8` | `7.58:1` / `6.99:1` | Metadata, table headers, secondary labels |
| `--border-subtle` | `#E2E8F0` | Card/table dividers | Structural | Card outlines and horizontal row borders |
| `--border-input` | `#64748B` | `#64748B` on `#FFFFFF` | `4.76:1` | Form input, select, and checkbox borders (WCAG 1.4.11) |

### 2.2 Action Accents
| Token | Hex | Pairing Checked | Verified Ratio | Usage |
| :--- | :--- | :--- | :--- | :--- |
| `--primary` | `#1D4ED8` | `#FFFFFF` on `#1D4ED8` | `6.70:1` | Active sidebar item, primary CTA button, focus ring on light |
| `--primary-hover` | `#1E40AF` | `#FFFFFF` on `#1E40AF` | `8.72:1` | Primary CTA hover/active state |
| `--focus-dark` | `#60A5FA` | `#60A5FA` on `#162436` | `6.17:1` | Keyboard focus ring inside dark sidebar |
| `--action-excel` | `#15803D` | `#FFFFFF` on `#15803D` | `5.02:1` | Excel export button and Confirm Receive action |
| `--action-danger` | `#B91C1C` | `#FFFFFF` on `#B91C1C` | `6.47:1` | PDF export / destructive confirmation buttons |

### 2.3 Semantic Status Tokens (Stock and Plan States)
Color is always paired with explicit text labels (never color alone).

| Status | Text Hex | Surface Hex | Verified Ratio | Left/Border Accent |
| :--- | :--- | :--- | :--- | :--- |
| **Aman / Selesai** | `#166534` | `#DCFCE7` | `6.49:1` | `#15803D` |
| **Menipis / Dipesan** | `#92400E` | `#FEF3C7` | `6.37:1` | `#D97706` |
| **Habis** | `#991B1B` | `#FEE2E2` | `6.80:1` | `#DC2626` |
| **DSS Alert Banner** | `#78350F` | `#FFFBEB` | `8.75:1` | `#D97706` |
| **Draf** | `#334155` | `#E2E8F0` | `8.58:1` | `#64748B` |

---

## 3. Typography and Numeric Formatting

- **Font Family:** System UI sans-serif stack (`"Plus Jakarta Sans", system-ui, -apple-system, "Segoe UI", sans-serif`) bundled locally or system-native for zero layout shift and crisp rendering on Windows counter PCs and Android phones.
- **Scale:**
  - Page title (`<h1>`): `1.5rem` (24px) desktop / `1.25rem` (20px) mobile, weight `700`, line-height `1.25`.
  - Section heading (`<h2>`): `1.125rem` (18px), weight `600`.
  - KPI value: `1.75rem` (28px), weight `700`, `tabular-nums`.
  - Body / table cell: `0.9375rem` (15px) for comfortable legibility across all age groups.
  - Table column headers / metadata: `0.8125rem` (13px), weight `600`, sentence case or subtle uppercase (`letter-spacing: 0.02em`).
- **Numeric Discipline (`font-variant-numeric: tabular-nums`):**
  - Applied to all Rupiah values (`Rp 24.000`, `Rp 83.000.000`), stock ratios (`12 / 50 meter`), and totals.
  - All currency and numeric table columns are **right-aligned**; text columns are **left-aligned**.

---

## 4. Layout Shell and Responsive Behavior

### 4.1 Three Explicit Breakpoint States
1. **Desktop (`>= 1024px`, `lg+`):** Collapsible sticky viewport-height left navigation sidebar (`256px` expanded / `80px` compact rail, `h-dvh`) with a YouTube-style three-line toggle button beside the circular CB icon and `TOKO CAHAYA BARU` header + sticky workspace top header (`56px`) carrying the right-corner **Profile dropdown** (`Pemilik Toko`: `Ganti Kata Sandi`, `Keluar`) + fluid workspace (`max-width: 1280px`, `24px` padding). Full multi-column tables and 4-column KPI strip.
2. **Tablet (`768px` to `1023px`, `md` to `lg`):** Compact sticky top bar (`56px`) with a `44x44px` icon-only three-line slide-over drawer trigger beside the circular CB icon and `TOKO CAHAYA BARU` (aligned identically inside the open drawer), and the **Profile dropdown** on the far right. KPI cards reflow into a `2x2` grid while tables remain structured (or switch to 2-column cards on dense 7-column checklists).
3. **Mobile (`< 768px`, `< md`):** Compact sticky top bar (`56px`, crisp `28x28px` circular CB icon on the left of `TOKO CAHAYA BARU`, and **Profile dropdown** on the far right), **fixed 5-slot bottom navigation bar** (`Dasbor`, `Stok`, `Restock`, `Laporan`, and `Kategori & Pemasok`) with reserved bottom safe-area scroll padding (`env(safe-area-inset-bottom)`), compact `2x2` KPI grid, and scannable stacked item cards with right-aligned 44px action buttons and zero horizontal page overflow. Modals anchor as scrollable bottom sheets on mobile so the on-screen keyboard never obscures focused inputs.

### 4.2 Brand Header, Iconography, and Navigation Structure (5 Destinations)
- **Official Logo & Favicon Usage:**
  - `/login`: Official store header (`web/static/img/header-logo.png`, `769x220`) rendered via protected CSS background (`role="img"`, `pointer-events: none`, context-menu and drag disabled so it cannot be right-click downloaded or opened in a new tab).
  - Desktop sidebar, tablet top bar/drawer, & mobile top bar: Circular CB icon (`web/static/img/icon-cb.png`, `256x256` source rendered crisply at `28x28px`) on the left of `TOKO CAHAYA BARU`.
  - Browser tabs: Circular CB favicon (`web/static/img/favicon.ico`, `favicon.png`).
- **Iconography (Phosphor Icons, MIT License):** Functional inline SVGs (Regular weight) live in `internal/ui/components/icons.templ` with zero external CDN or icon-font dependencies. Icons are always paired with clear text labels and carry `aria-hidden="true"` (icon-only close buttons carry `aria-label`). Standard sizes: `20px` (`w-5 h-5`) for navigation/alerts and `16px` (`w-4 h-4`) for action buttons.

Every navigation link points to a live destination from [ARCHITECTURE.md](ARCHITECTURE.md#4-http-and-htmx-route-contracts):

1. `Dasbor Ringkasan` (`/dasbor`, Phosphor `squares-four`)
2. `Data Stok Barang` (`/barang`, Phosphor `package`)
3. `Rekomendasi Restock` (`/restock`, Phosphor `shopping-cart-simple`)
4. `Laporan Stok` (`/laporan`, Phosphor `file-text`)
5. `Kategori & Pemasok` (`/master`, Phosphor `folders`)

**Header Profile Dropdown (Top-Right on All Viewports):** Displays `Pemilik Toko` (`user-circle` + `caret-down`) and opens a menu containing `Ganti Kata Sandi` (`key`, opens `/pengaturan/sandi` modal) and `Keluar` (`sign-out`, `POST /logout`). Closes on outside click or `Escape`. Active navigation items use `#1D4ED8` fill on sidebar/drawer or top indicator + bold text on mobile bottom nav, with `aria-current="page"`.

### 4.3 Radius and Elevation Discipline
- **Border Radius:** `8px` for cards/modals, `6px` for buttons and form inputs, `4px` for status badges. No pill-shaped inputs or cards.
- **Elevation:** Cards and tables sit flat with `1px solid #E2E8F0` borders. Only modals, drawers, and toast notifications carry a subtle shadow (`0 10px 25px rgba(15, 23, 42, 0.12)`).

---

## 5. Reusable Component Specifications

| Component | Behavior and Rules |
| :--- | :--- |
| **KPI Card** | Title, large `tabular-nums` count, compact factual sub-line (e.g., `7 kategori aktif`, `87% dari total`). Optional colored top/left border only on semantic status cards (`Aman`, `Menipis`, `Habis`). |
| **DSS Alert Banner** | Shown on Dashboard only when `critical_count > 0`. Displays exact count (`32 barang perlu restock`) and direct link button `Buka Rekomendasi Restock`. Hidden when `critical_count = 0`. |
| **Multi-Attribute Search Bar** | Full-width text input with placeholder `Cari nama barang, merek, watt, ukuran kabel...` wired to HTMX (`hx-get="/barang"`, `hx-trigger="input changed delay:250ms, search"`), paired with Category select, Status select, and Sort select. |
| **Quick Update Modal** | Triggered by `Ubah Stok` on any item row. Shows item name + specs + current stock, numeric `Stok Terkini` input (with `-` / `+` 44px step buttons), `Jenis Pembaruan` select (`Pengecekan Fisik`, `Penerimaan Restock`, `Koreksi Manual`), optional `Harga Beli Terbaru (Rp)` input, and `Simpan` / `Batal` buttons. |
| **Stock & Price History Drawer** | Slide-over panel showing chronological rows from `riwayat_pembaruan_stok`: date/time (WIB), update type badge, `stok_sebelum -> stok_sesudah`, and recorded `harga_beli_terbaru`. |
| **Toast Notification** | Top-right accessible `aria-live="polite"` popup (`#toast-root`) rendered via `HX-Trigger-After-Settle` (`handler.TriggerSuccess` / `handler.TriggerError`) or `[data-flash-toast]` on redirect; displays Phosphor `check-circle` (success) or `warning` (error), title, message, and `Tutup` button; auto-dismisses after 4.5s. Required after password changes, sign-out, and every CRUD action (create/update/deactivate item, Quick Update, category/supplier CRUD, restock plan create/receive). |
| **Confirmation Dialog** | Accessible modal (`role="dialog"`, Escape/backdrop/`Batal` to cancel, bottom-sheet on mobile) required before destructive or account-sensitive actions (`Keluar`, `Ganti Kata Sandi`, item/category/supplier deactivation, draft deletion). Never use browser `window.confirm()`. |
| **Empty, Loading & Error States** | Every table and drawer defines all 3 states: explicit empty message with direct next action (e.g., `Belum ada data barang.` + `Tambah Barang`), HTMX `hx-indicator` loading text (`Memuat data...`), and clear error banner with retry action. |

---

## 6. Screen Specifications (All 8 Views)

### Screen 1: Login (`/login`)
- Centered single card (`max-width: 400px`) on `#F4F6F8` canvas.
- Store header: **Toko Alat-Alat Listrik Cahaya Baru** and subtitle `Sistem Pendataan Stok`.
- Single `<label for="password">Kata Sandi</label>` + password input (with accessible show/hide toggle button) + full-width primary button `Masuk`.
- Inline error alert above the button on wrong password or rate-limit cooldown.

### Screen 2: Dasbor Ringkasan (`/dasbor`)
- Top bar: `Dasbor Ringkasan` + last updated timestamp (WIB) from latest `diperbarui_pada`.
- 4 KPI cards: `Total Jenis Barang`, `Stok Aman`, `Stok Menipis`, `Stok Habis`.
- Conditional DSS Alert Banner (when critical items > 0).
- `Barang Prioritas Restock` table showing top 10 critical items (`Habis` first, then `Menipis` ascending by stock) with columns: Nama Barang & Spesifikasi, Kategori, Merek, Stok / Min, Status, and quick action button `Ubah Stok`.

### Screen 3: Manajemen Data Stok Barang (`/barang`)
- Header: `Data Stok Barang` + primary button `+ Tambah Barang`.
- Filter toolbar: Multi-attribute search input, `Kategori` dropdown, `Status` dropdown (`Semua`, `Habis`, `Menipis`, `Aman`), `Urutkan` dropdown (`Stok Terendah`, `Nama A-Z`, `Terakhir Diperbarui`).
- Table columns: Nama Barang & Spesifikasi, Kategori / Merek, Harga Beli, Harga Jual, Stok / Min, Status, Aksi (`Ubah Stok`, `Riwayat`, `Edit`).
- Mobile view reflows each row into a clean card with item name/spec, status badge, prices, stock ratio, and full-width `Ubah Stok` button.
- Create/Edit modal groups fields cleanly: Identity (Nama, Kategori, Merek, Spesifikasi Teknis, Satuan, Pemasok Utama), Pricing (Harga Beli, Harga Jual), and Thresholds (Stok Terkini, Batas Minimum, Stok Target).

### Screen 4: Rekomendasi Restock Otomatis (`/restock`)
- Header: `Rekomendasi Restock` + secondary link `Riwayat Rencana` (`/restock/rencana`).
- Compact summary bar showing real totals: critical item count and live estimated capital total (updated via Alpine.js as rows are checked/unchecked or quantities adjusted).
- Interactive table: Checkbox (select all / per item), Barang & Spesifikasi, Stok / Min, editable `Jumlah Beli` numeric input (pre-filled with `MAX(stok_target - stok_terkini, 1)`), Harga Beli Acuan, live Estimasi Subtotal, and Pemasok / Jalur Belanja selector.
- Action bar at bottom: optional `Catatan` input, `Simpan Draf`, `Simpan & Pesan`, and primary `Buat Daftar Belanja (PDF)` (saves plan and opens/downloads PDF).

### Screen 5: Riwayat & Penerimaan Rencana Restock (`/restock/rencana` & `/restock/rencana/{id}`)
- Filter tabs: `Semua`, `Draf`, `Dipesan`, `Selesai`.
- Plan table: No. Dokumen (`RST-YYYYMMDD-XX`), Tanggal, Jalur Belanja, Jumlah Item, Estimasi Total, Status badge, Aksi (`Detail`, `Cetak PDF`).
- Detail page shows full snapshot line items and status transition buttons:
  - `Draf`: `Tandai Dipesan`, `Cetak PDF`, `Hapus Draf`.
  - `Dipesan`: `Terima Barang` (opens receiving confirmation modal to confirm received counts and latest purchase prices, then marks `Selesai`), `Cetak PDF`.
  - `Selesai`: Read-only archive + `Cetak PDF`.

### Screen 6: Laporan Stok & Rekapitulasi (`/laporan`)
- Header: `Laporan Stok` + action buttons `Cetak / PDF` and `Ekspor Excel` (Excel disabled/hidden on Restock tab where PDF is the specified format).
- 3 Tabs:
  1. `Laporan Stok Terkini`: Category & status filters + preview table matching Report 1.
  2. `Daftar Belanja Restock`: Lists saved restock plans with one-click `Cetak PDF` matching Report 2.
  3. `Rekap Nilai per Kategori`: Summary table (Kategori Barang, Jumlah Item, Item Aman, Item Kritis, Estimasi Nilai Modal) + `TOTAL KESELURUHAN` row matching Report 3.

### Screen 7: Kategori & Pemasok (`/master`)
- 2 Tabs: `Kategori` and `Pemasok`.
- `Kategori` tab: `+ Tambah Kategori` button; table with Nama Kategori, Deskripsi, Jumlah Barang Aktif, Aksi (`Edit`, `Nonaktifkan`).
- `Pemasok` tab: `+ Tambah Pemasok` button; filter by `Jenis Jalur`; table with Nama Pemasok, Jenis Jalur badge, Kontak, Alamat / Tautan, Aksi (`Edit`, `Nonaktifkan`).

### Screen 8: Ganti Kata Sandi (`/pengaturan/sandi` Modal)
- Triggered from the top-right header profile dropdown.
- Fields: `Kata Sandi Saat Ini`, `Kata Sandi Baru` (minimum 8 characters), `Konfirmasi Kata Sandi Baru`.
- Buttons: `Batal`, `Simpan Kata Sandi`.

---

## 7. Accessibility and Interaction Standards

- **Base CSS affordances (`web/src/input.css`):**
  - Set `cursor: pointer` on all enabled `a[href]`, `button`, `select`, `summary`, `input[type="checkbox"]`, and `label[for]`; set `cursor: not-allowed` on disabled controls.
  - Visible 2px solid focus outline (`:focus-visible`) with 2px offset (`#1D4ED8` on light surfaces, `#60A5FA` on dark sidebar). Never remove outlines without replacement.
- **Native semantics:** Use `<button type="button|submit">` for actions and `<a href>` for navigation. Include `<html lang="id">`, unique `<title>` per page, landmarks (`<nav>`, `<main>`), one `<h1>`, and explicit `<label for>` on every input.
- **Touch & Keyboard:** All interactive controls meet minimum `44x44px` hit areas on mobile with at least `8px` spacing between adjacent buttons. Every modal and mobile drawer closes on `Escape` and returns focus cleanly.
- **Zoom Resilience:** Layout remains readable and unclipped at 200% browser zoom without horizontal page scroll.
- **Reduced Motion:** Wrap all transitions in `@media (prefers-reduced-motion: no-preference)`.

---

## 8. Print and PDF Visual Alignment

Generated PDFs (`maroto/v2`) mirror the web interface's restraint:
- Deep navy (`#162436`) store header and table header fill with white bold text.
- Clean 1pt borders (`#CBD5E1`), subtle alternating row fill (`#F8FAFC`), right-aligned tabular Rupiah numbers.
- High-contrast text labels (`Habis`, `Menipis`, `Aman`) that remain legible when printed on monochrome/black-and-white store printers.
