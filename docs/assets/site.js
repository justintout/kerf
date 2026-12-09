// kerf.justintout.com — A playable fake-real kerf app on a workshop cutting mat.
// Live Markdown editor + Split view + interactive checkboxes + native SVG Mermaid +
// --review JSON gates + startup speed race + fake Electron desktop gag + ⌘K palette.

(() => {
  const root = document.documentElement;
  const REPO = "justintout/kerf";
  const THEMES = [
    { id: "obsidian-ink", dark: true, dots: ["#101216", "#60a5fa", "#34d399"] },
    { id: "paper", dark: false, dots: ["#faf9f6", "#2563eb", "#059669"] },
    { id: "tokyo-night", dark: true, dots: ["#1a1b26", "#7aa2f7", "#9ece6a"] },
    { id: "catppuccin-mocha", dark: true, dots: ["#1e1e2e", "#89b4fa", "#a6e3a1"] },
    { id: "github-light", dark: false, dots: ["#ffffff", "#0969da", "#1a7f37"] },
    { id: "gruvbox-dark", dark: true, dots: ["#282828", "#fabd2f", "#b8bb26"] },
  ];

  let customAccent = "";
  let latestVersion = "";

  const storedTheme = (() => {
    try { return localStorage.getItem("kerf-theme"); } catch { return null; }
  })();
  if (storedTheme && THEMES.some((t) => t.id === storedTheme)) {
    root.dataset.theme = storedTheme;
  }

  function currentTheme() {
    if (root.dataset.theme) return root.dataset.theme;
    return matchMedia("(prefers-color-scheme: light)").matches ? "paper" : "obsidian-ink";
  }

  function applyTheme(id, silent) {
    if (!THEMES.some((t) => t.id === id)) return;
    root.dataset.theme = id;
    customAccent = "";
    root.style.removeProperty("--accent");
    try { localStorage.setItem("kerf-theme", id); } catch {}
    syncThemeUI();
    if (!silent) showToast(`theme -> ${id}`);
  }

  function setCustomAccent(hex) {
    customAccent = hex;
    if (hex) root.style.setProperty("--accent", hex);
    else root.style.removeProperty("--accent");
    syncThemeUI();
  }

  function prefersReducedMotion() {
    return matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  function syncThemeUI() {
    const id = currentTheme();
    document.querySelectorAll("[data-theme-choice]").forEach((b) => {
      const active = b.dataset.themeChoice === id;
      if (b.getAttribute("role") === "menuitemradio") {
        b.setAttribute("aria-checked", String(active));
      } else {
        b.setAttribute("aria-pressed", String(active));
      }
    });
    document.querySelectorAll("[data-status-theme]").forEach((el) => {
      el.textContent = customAccent ? `${id} (${customAccent})` : id;
    });
    const tomlTheme = document.querySelector("[data-toml-preview]");
    if (tomlTheme) {
      tomlTheme.textContent = buildConfigToml(id, customAccent);
    }
  }

  function buildConfigToml(themeId, accentHex) {
    return `# ~/.config/kerf/config.toml (hot-reloads on save!)
theme = "${themeId}"
${accentHex ? `\n[theme_overrides]\naccent = "${accentHex}"\n` : ""}
[typography]
# mono_font = "Fira Code"
font_size = 15
line_height = 1.55
max_prose_width = 820

[behavior]
watch = true
vim_keys = true
sync_split = true`;
  }

  function isMobileDevice() {
    return /iphone|ipad|ipod|android/i.test(navigator.userAgent || "");
  }

  function detectOS() {
    const ua = (navigator.userAgentData?.platform || navigator.platform || navigator.userAgent || "").toLowerCase();
    if (ua.includes("win")) return "windows";
    if (ua.includes("mac")) return "macos";
    if (ua.includes("linux") || ua.includes("x11")) return "linux";
    return "windows";
  }

  let activeOS = detectOS();
  root.dataset.os = activeOS;

  function applyOS(os, silent) {
    if (!["windows", "macos", "linux"].includes(os)) return;
    activeOS = os;
    root.dataset.os = os;
    document.querySelectorAll("[data-os-choice]").forEach((b) => {
      b.setAttribute("aria-pressed", String(b.dataset.osChoice === os));
    });
    const modK = os === "macos" ? "⌘K" : "Ctrl+K";
    document.querySelectorAll("[data-mod-k]").forEach((el) => (el.textContent = modK));
    const binNames = {
      windows: ["kerf.exe", "electron-md.exe"],
      macos: ["Kerf.app", "electron-md.app"],
      linux: ["kerf", "electron-md"],
    }[os];
    document.querySelectorAll("[data-kerf-bin]").forEach((el) => (el.textContent = binNames[0]));
    document.querySelectorAll("[data-elec-bin]").forEach((el) => (el.textContent = binNames[1]));
    const dl = (silent && isMobileDevice())
      ? DOWNLOADS.mobile
      : (DOWNLOADS[os] || DOWNLOADS.windows);
    document.querySelectorAll("[data-os-download]").forEach((a) => {
      a.href = dl.url;
      const lbl = a.querySelector("[data-os-label]");
      if (lbl) lbl.textContent = dl.label;
    });
    if (!silent) {
      const label = { windows: "Windows 11", macos: "macOS", linux: "Linux (GNOME)" }[os];
      showToast(`window chrome -> ${label}`);
    }
  }

  const DOWNLOADS = {
    macos: { label: "Download Kerf.dmg", short: "macOS (.dmg)", url: `https://github.com/${REPO}/releases/latest/download/Kerf.dmg` },
    windows: { label: "Download Windows .zip", short: "Windows (.zip)", url: `https://github.com/${REPO}/releases/latest/download/kerf-windows-amd64.zip` },
    linux: { label: "Download Linux .tar.gz", short: "Linux (.tar.gz)", url: `https://github.com/${REPO}/releases/latest/download/kerf-linux-amd64.tar.gz` },
    mobile: { label: "Download kerf", short: "All releases", url: `https://github.com/${REPO}/releases/latest` },
  };

  /* ----------------------------------------------------------------
     Toast & GPU Confetti Sparks
     ---------------------------------------------------------------- */
  let toastTimer = null;
  function showToast(msg) {
    let el = document.querySelector(".toast");
    if (!el) {
      el = document.createElement("div");
      el.className = "toast";
      el.setAttribute("role", "status");
      el.setAttribute("aria-live", "polite");
      document.body.appendChild(el);
    }
    el.textContent = msg;
    el.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove("show"), 2000);
  }

  function burstSparks(x, y) {
    if (prefersReducedMotion()) return;
    const cs = getComputedStyle(root);
    const colors = [
      cs.getPropertyValue("--accent").trim() || "#60a5fa",
      cs.getPropertyValue("--tip").trim() || "#34d399",
      cs.getPropertyValue("--note").trim() || "#a78bfa",
      cs.getPropertyValue("--warning").trim() || "#fbbf24",
    ];
    for (let i = 0; i < 26; i++) {
      const s = document.createElement("span");
      s.className = "spark";
      const angle = (Math.PI * 2 * i) / 26 + (Math.random() - 0.5) * 0.35;
      const dist = 48 + Math.random() * 110;
      s.style.left = `${x}px`;
      s.style.top = `${y}px`;
      s.style.background = colors[i % colors.length];
      s.style.setProperty("--dx", `${Math.cos(angle) * dist}px`);
      s.style.setProperty("--dy", `${Math.sin(angle) * dist - 28}px`);
      s.style.setProperty("--rot", `${(Math.random() * 360 - 180).toFixed(0)}deg`);
      document.body.appendChild(s);
      setTimeout(() => s.remove(), 760);
    }
  }

  function esc(s) {
    return String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  }

  /* ----------------------------------------------------------------
     THE VIRTUAL WORKSPACE FILES (The entire website IS Markdown!)
     ---------------------------------------------------------------- */
  const INITIAL_FILES = {
    "README.md": {
      tag: "start",
      content: `# kerf

**A Markdown viewer that opens before your finger leaves the Enter key.**

//scribble Wait: you're reading this website inside a fake web clone of kerf. Press 3 to edit this sentence live, t for themes, or close the window to race Electron.

{{ctas}}

## Wait, why does this exist?

Because opening a 3 KB \`README.md\` shouldn't spin up 4 Chromium processes and 512 MB of RAM. **kerf** is a single native Go + [Gio](https://gioui.org) binary that draws Markdown straight onto your GPU (Metal, Direct3D, or Wayland/Vulkan).

- [x] ~150ms cold start to Frame 1 (embedded Go fonts, zero OS font scan)
- [x] Warm \`~15ms\` tab reuse via \`kerf notes.md --reuse\`
- [x] Pure-Go GPU Mermaid diagrams (zero headless browsers!)
- [x] Human-in-the-loop \`--review\` mode for coding agents
- [ ] Click me! In the real app this flips ONE byte on disk. Here it mutates Split view live.

> [!TIP]
> Hit **3** (or click **Split** top-right) and literally rewrite this page. Try typing a \`mermaid\` fenced block or a \`- [ ]\` task list. We cannot stop you.

## 30 seconds of the real native app

{{video}}

## Poke around the other tabs (or press \`f\` for the file drawer)

| File | What's inside |
| :--- | :--- |
| \`AGENTS.md\` | Review an AI agent's terrible Friday deploy plan + live \`--follow\` stream |
| \`MERMAID.md\` | Live-editable Mermaid diagrams (plus a pie chart of Electron's RAM) |
| \`SPEED.md\` | Run the real-time Startup Race |
| \`THEMES.md\` | Paint all 6 real kerf themes or pick a live custom accent hex |
| \`DOWNLOAD.md\` | Grab the signed macOS DMG, Windows ZIP, or Linux tarball |`,
    },

    "AGENTS.md": {
      tag: "--review",
      autoReview: true,
      content: `# Agent Plan: Friday 4:55 PM Deploy

//scribble Review mode is ON. Click "+ note" on any block below to roast this agent's plan, then hit Approve (0) or Request Changes (10) up top.

> [!WARNING]
> **Agent Confidence: 99.4% (suspiciously high).** Reviewing \`kerf plan.md --review --review-out review.json\`.

## Proposed changes

1. Drop the staging database because it "looked dusty"
2. Rewrite the Unix socket handler without \`chmod 0600\` so "everyone can collaborate"
3. Roll straight to 100% of production traffic at 4:55 PM on Friday

- [x] Generated 14 diagrams nobody asked for
- [ ] Actually ran \`go test ./...\`
- [ ] Asked a human before deleting prod

## Live \`--follow\` streaming

Don't wait for EOF. Pipe an LLM straight into \`kerf - --follow\` and watch Frame 1 open immediately:

{{stream}}

## Exit codes & machine contract

| Exit Code | Decision | What your agent does next |
| :--- | :--- | :--- |
| \`0\` | \`approved\` | Proceed with the plan |
| \`10\` | \`changes_requested\` | Read line-anchored \`comments[]\` from stdout JSON and revise |
| \`20\` | \`dismissed\` | Human closed the window; abort safely |

\`\`\`bash
# Pop a review gate from any script or coding agent
kerf plan.md --review --review-out review.json

# Print the bundled agent skill (install into ~/.claude/skills/kerf/SKILL.md)
kerf skill

# Or let agents discover every flag as JSON
kerf --help-json
\`\`\`

Need the static reference for your agent's context? See [agents.html](agents.html).`,
    },

    "MERMAID.md": {
      tag: "GPU",
      content: `# Diagrams without a web browser

We wrote a Mermaid parser & layout engine from scratch in stdlib Go so you don't need 140 MB of Chromium just to draw three boxes and an arrow.

//scribble Pick a preset below, or hit 3 (Split) and edit the mermaid code block live.

{{mermaid-lab}}

## Try editing this live block (press 3!)

\`\`\`mermaid
flowchart LR
  Need[Read 12 lines of MD] --> Choice{Use Electron?}
  Choice -->|No| Kerf[kerf: ~150ms]
  Choice -->|Yes| Pain[612 MB RAM]
  Pain -->|regret| Kerf
\`\`\`

## Supported natively in pure Go

- \`flowchart\` / \`graph\` (\`LR\`, \`RL\`, \`TD\`, \`BT\`) with rounded, diamond, and cylinder nodes
- \`sequenceDiagram\` with actors, arrows, and activation lifelines
- \`stateDiagram-v2\` with transitions and start/end dots
- \`pie\` charts painted straight onto Gio GPU vector paths`,
    },

    "SPEED.md": {
      tag: "~150ms",
      content: `# The Startup Race

When you open a Markdown file, your brain expects it to be there *now* — not after a splash screen, a V8 cold start, and a white flash.

{{race}}

//scribble Psst: close this window to reveal the fake "electron-md" desktop icon on the cutting mat. Trust me.

## How kerf stays absurdly quick

- **Embedded Go fonts (\`text.NoSystemFonts()\`)** — skips the ~200ms+ OS font-directory scan on startup.
- **Immediate-mode GPU rendering** — Gio talks straight to Metal, Direct3D, or Wayland/Vulkan with zero DOM or WebView layer.
- **Async Chroma + image decode** — Frame 1 paints prose immediately while syntax colors and local PNG/WebP/GIF images stream in behind it.
- **Warm \`~15ms\` IPC (\`--reuse\`)** — hands new tabs to your already-open window over a Unix socket (Linux/macOS) or authenticated loopback (Windows).

\`\`\`bash
# Open in your existing kerf window (~15ms CLI, ~2ms socket IPC)
kerf architecture.md --reuse --anchor=#pipeline
\`\`\``,
    },

    "THEMES.md": {
      tag: "6x",
      content: `# Paint the saw

kerf ships with **6 built-in themes** and hot-reloads \`config.toml\` the millisecond you hit save. Click any palette below — or hijack the accent color live with the picker.

{{theme-lab}}

//scribble Hit "t" on your keyboard anywhere in the app to pop the theme picker.

## Where \`config.toml\` lives

| OS | Default path |
| :--- | :--- |
| **macOS** | \`~/Library/Application Support/kerf/config.toml\` |
| **Linux** | \`~/.config/kerf/config.toml\` (or \`$XDG_CONFIG_HOME\`) |
| **Windows** | \`%APPDATA%\\kerf\\config.toml\` |

Press \`Ctrl/Cmd + ,\` inside kerf to open your config directly in your default editor.`,
    },

    "DOWNLOAD.md": {
      tag: "get",
      content: `# Take the real one home

This webpage is fun, sure, but it's still running inside your web browser (ironic, we know). Download the real GPU-accelerated binary — one file, MIT licensed, zero telemetry.

{{downloads}}

## Build from source (Go 1.26+)

\`\`\`bash
git clone https://github.com/justintout/kerf.git
cd kerf
make build          # Linux (Wayland + X11)
make build-macos    # macOS Universal Kerf.app bundle
make build-windows  # Windows kerf.exe (pure Go, zero CGO!)
\`\`\`

## Essential keybindings

| Key | Action |
| :--- | :--- |
| \`Ctrl/Cmd + K\` | Command Palette (works on this site too!) |
| \`1\` / \`2\` / \`3\` | Switch **Styled** / **Raw** / **Split** view |
| \`f\` / \`o\` / \`z\` | Toggle File Drawer / TOC Outline / Zen Chrome |
| \`t\` | Theme Picker popover |
| \`/\` | In-document search |
| \`Ctrl/Cmd + O\` | Native OS file picker |`,
    },
  };

  /* ----------------------------------------------------------------
     MINI PURE-JS MERMAID -> THEME-REACTIVE SVG RENDERER
     (Supports flowchart LR/TD, pie, and sequenceDiagram live!)
     ---------------------------------------------------------------- */
  function renderMermaidSVG(code) {
    const lines = code.split(/\r?\n/).map((l) => l.trim()).filter((l) => l && !l.startsWith("%%"));
    const head = (lines[0] || "").toLowerCase();

    // 1. PIE CHART
    if (head.startsWith("pie")) {
      const titleLine = lines.find((l) => l.toLowerCase().startsWith("title "));
      const title = titleLine ? titleLine.slice(6).trim() : "";
      const slices = [];
      for (const l of lines.slice(1)) {
        const m = l.match(/^"([^"]+)"\s*:\s*([0-9.]+)/);
        if (m) slices.push({ label: m[1], val: parseFloat(m[2]) });
      }
      if (!slices.length) return `<svg viewBox="0 0 320 80"><text x="160" y="44" text-anchor="middle" fill="var(--fg-muted)" font-family="JetBrains Mono" font-size="12">Add "Label" : 42 lines</text></svg>`;
      const total = slices.reduce((a, b) => a + b.val, 0) || 1;
      const palette = ["var(--caution)", "var(--note)", "var(--tip)", "var(--warning)", "var(--accent)"];
      let angle = -Math.PI / 2;
      const cx = 110, cy = 105, r = 72;
      let paths = "", legend = "";
      slices.forEach((s, i) => {
        const sweep = (s.val / total) * Math.PI * 2;
        const x1 = cx + r * Math.cos(angle);
        const y1 = cy + r * Math.sin(angle);
        angle += sweep;
        const x2 = cx + r * Math.cos(angle);
        const y2 = cy + r * Math.sin(angle);
        const large = sweep > Math.PI ? 1 : 0;
        const col = palette[i % palette.length];
        paths += `<path d="M ${cx} ${cy} L ${x1.toFixed(1)} ${y1.toFixed(1)} A ${r} ${r} 0 ${large} 1 ${x2.toFixed(1)} ${y2.toFixed(1)} Z" fill="${col}" stroke="var(--bg)" stroke-width="2"/>`;
        const ly = 54 + i * 28;
        legend += `<rect x="215" y="${ly - 10}" width="12" height="12" rx="3" fill="${col}"/>
          <text x="234" y="${ly}" fill="var(--fg)" font-family="JetBrains Mono" font-size="11.5">${esc(s.label)} (${Math.round((s.val / total) * 100)}%)</text>`;
      });
      return `<svg viewBox="0 0 430 205" xmlns="http://www.w3.org/2000/svg">
        ${title ? `<text x="215" y="20" text-anchor="middle" fill="var(--fg-heading)" font-family="Inter" font-weight="700" font-size="13">${esc(title)}</text>` : ""}
        ${paths}${legend}
      </svg>`;
    }

    // 2. SEQUENCE DIAGRAM
    if (head.startsWith("sequencediagram")) {
      const actors = [];
      const msgs = [];
      const addActor = (a) => { if (a && !actors.includes(a)) actors.push(a); };
      for (const l of lines.slice(1)) {
        const m = l.match(/^([A-Za-z0-9_]+)\s*(->>|-->>|->|-->)\s*([A-Za-z0-9_]+)\s*:\s*(.+)$/);
        if (m) {
          addActor(m[1]); addActor(m[3]);
          msgs.push({ from: m[1], dashed: m[2].startsWith("--"), to: m[3], text: m[4] });
        }
      }
      if (!actors.length) return `<svg viewBox="0 0 320 80"><text x="160" y="44" text-anchor="middle" fill="var(--fg-muted)" font-family="JetBrains Mono" font-size="12">Type A->>B: Hello</text></svg>`;
      const gap = Math.max(135, Math.floor(460 / Math.max(actors.length, 1)));
      const W = Math.max(420, actors.length * gap + 40);
      const H = 90 + msgs.length * 42;
      const ax = (name) => 60 + actors.indexOf(name) * gap;
      let svg = `<svg viewBox="0 0 ${W} ${H}" xmlns="http://www.w3.org/2000/svg">
        <defs><marker id="seqArr" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M0 1 L9 5 L0 9 Z" fill="var(--accent)"/></marker></defs>`;
      actors.forEach((a) => {
        const x = ax(a);
        svg += `<line x1="${x}" y1="44" x2="${x}" y2="${H - 18}" stroke="var(--border)" stroke-dasharray="4 4" stroke-width="1.5"/>
          <rect x="${x - 42}" y="12" width="84" height="30" rx="7" fill="var(--bg-selected)" stroke="var(--accent)" stroke-width="1.5"/>
          <text x="${x}" y="31" text-anchor="middle" fill="var(--fg-heading)" font-family="JetBrains Mono" font-size="11.5" font-weight="600">${esc(a)}</text>`;
      });
      msgs.forEach((m, i) => {
        const y = 74 + i * 42;
        const x1 = ax(m.from), x2 = ax(m.to);
        const mx = (x1 + x2) / 2;
        svg += `<line x1="${x1}" y1="${y}" x2="${x2 + (x2 > x1 ? -8 : 8)}" y2="${y}" stroke="var(--accent)" stroke-width="1.8" ${m.dashed ? 'stroke-dasharray="5 3"' : ""} marker-end="url(#seqArr)"/>
          <text x="${mx}" y="${y - 7}" text-anchor="middle" fill="var(--fg)" font-family="JetBrains Mono" font-size="10.5">${esc(m.text)}</text>`;
      });
      return svg + "</svg>";
    }

    // 3. FLOWCHART / GRAPH (default)
    const nodes = new Map();
    const edges = [];
    const parseNodeToken = (tok) => {
      tok = tok.trim();
      let m = tok.match(/^([A-Za-z0-9_]+)\s*\[([^\]]+)\]$/);
      if (m) return { id: m[1], label: m[2], shape: "rect" };
      m = tok.match(/^([A-Za-z0-9_]+)\s*\{([^}]+)\}$/);
      if (m) return { id: m[1], label: m[2], shape: "diamond" };
      m = tok.match(/^([A-Za-z0-9_]+)\s*\(([^)]+)\)$/);
      if (m) return { id: m[1], label: m[2], shape: "round" };
      m = tok.match(/^([A-Za-z0-9_]+)$/);
      if (m) return { id: m[1], label: m[1], shape: "rect" };
      return null;
    };
    const ensureNode = (n) => {
      if (!n) return;
      if (!nodes.has(n.id) || n.label !== n.id) nodes.set(n.id, n);
    };

    for (const l of lines.slice(1)) {
      const m = l.match(/^(.+?)\s*-->(?:\|([^|]+)\|)?\s*(.+)$/);
      if (!m) continue;
      const a = parseNodeToken(m[1]);
      const b = parseNodeToken(m[3]);
      if (a && b) {
        ensureNode(a);
        ensureNode(b);
        edges.push({ from: a.id, to: b.id, label: (m[2] || "").trim() });
      }
    }

    const list = [...nodes.values()];
    if (!list.length) {
      return `<svg viewBox="0 0 360 80"><text x="180" y="44" text-anchor="middle" fill="var(--fg-muted)" font-family="JetBrains Mono" font-size="12">Type A[Start] --&gt; B[kerf!]</text></svg>`;
    }

    // Assign topological columns (left-to-right layers)
    const layer = new Map();
    list.forEach((n) => layer.set(n.id, 0));
    for (let pass = 0; pass < list.length; pass++) {
      edges.forEach((e) => {
        const next = (layer.get(e.from) || 0) + 1;
        if (next > (layer.get(e.to) || 0) && next < list.length) layer.set(e.to, next);
      });
    }
    const cols = new Map();
    list.forEach((n) => {
      const c = layer.get(n.id) || 0;
      if (!cols.has(c)) cols.set(c, []);
      cols.get(c).push(n);
    });

    const colW = 164, rowH = 74, padX = 24, padY = 26;
    const pos = new Map();
    let maxCol = 0, maxRow = 1;
    for (const [c, arr] of cols.entries()) {
      maxCol = Math.max(maxCol, c);
      maxRow = Math.max(maxRow, arr.length);
      arr.forEach((n, r) => {
        pos.set(n.id, { x: padX + c * colW, y: padY + r * rowH, w: 126, h: 44 });
      });
    }
    const W = (maxCol + 1) * colW + padX;
    const H = maxRow * rowH + padY * 1.5;

    let svg = `<svg viewBox="0 0 ${W} ${H}" xmlns="http://www.w3.org/2000/svg">
      <defs><marker id="flArr" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M0 1.2 L9 5 L0 8.8 Z" fill="var(--fg-muted)"/></marker></defs>`;

    edges.forEach((e) => {
      const p1 = pos.get(e.from), p2 = pos.get(e.to);
      if (!p1 || !p2) return;
      const x1 = p1.x + p1.w, y1 = p1.y + p1.h / 2;
      const x2 = p2.x - 4, y2 = p2.y + p2.h / 2;
      const cx = (x1 + x2) / 2;
      const path = x2 >= x1
        ? `M ${x1} ${y1} C ${cx} ${y1}, ${cx} ${y2}, ${x2} ${y2}`
        : `M ${p1.x + p1.w / 2} ${p1.y + p1.h} Q ${(p1.x + p2.x) / 2} ${H - 6}, ${p2.x + p2.w / 2} ${p2.y + p2.h + 4}`;
      svg += `<path d="${path}" fill="none" stroke="var(--fg-muted)" stroke-width="1.8" marker-end="url(#flArr)"/>`;
      if (e.label) {
        const lx = (x1 + x2) / 2, ly = (y1 + y2) / 2 - 6;
        svg += `<rect x="${lx - 22}" y="${ly - 10}" width="44" height="15" rx="4" fill="var(--bg)"/>
          <text x="${lx}" y="${ly + 1}" text-anchor="middle" fill="var(--tip)" font-family="JetBrains Mono" font-size="9.5" font-weight="600">${esc(e.label)}</text>`;
      }
    });

    list.forEach((n, idx) => {
      const p = pos.get(n.id);
      const stroke = n.shape === "diamond" ? "var(--warning)" : idx === list.length - 1 ? "var(--tip)" : "var(--accent)";
      const fill = idx === 0 ? "var(--bg-subtle)" : "var(--bg-elevated)";
      if (n.shape === "diamond") {
        const mx = p.x + p.w / 2, my = p.y + p.h / 2;
        svg += `<polygon points="${mx},${p.y - 4} ${p.x + p.w},${my} ${mx},${p.y + p.h + 4} ${p.x},${my}" fill="${fill}" stroke="${stroke}" stroke-width="1.8"/>`;
      } else {
        const rx = n.shape === "round" ? 22 : 9;
        svg += `<rect x="${p.x}" y="${p.y}" width="${p.w}" height="${p.h}" rx="${rx}" fill="${fill}" stroke="${stroke}" stroke-width="1.7"/>`;
      }
      svg += `<text x="${p.x + p.w / 2}" y="${p.y + p.h / 2 + 4}" text-anchor="middle" fill="var(--fg-heading)" font-family="JetBrains Mono" font-size="10.5" font-weight="600">${esc(n.label.slice(0, 19))}</text>`;
    });

    return svg + "</svg>";
  }

  /* ----------------------------------------------------------------
     MINI MARKDOWN PARSER WITH LINE NUMBERS, CHECKBOXES & WIDGETS
     ---------------------------------------------------------------- */
  function formatInline(raw, query) {
    let s = esc(raw);
    s = s.replace(/`([^`]+)`/g, "<code>$1</code>");
    s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
    s = s.replace(/\*([^*]+)\*/g, "<em>$1</em>");
    s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, text, href) => {
      const ext = /^https?:\/\//.test(href) ? ' target="_blank" rel="noopener"' : "";
      return `<a href="${href}"${ext}>${text}</a>`;
    });
    if (query) {
      const safeQ = query.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      s = s.replace(new RegExp(`(${safeQ})(?![^<]*>)`, "gi"), '<mark class="search-match">$1</mark>');
    }
    return s;
  }

  function parseMarkdownBlocks(text) {
    const lines = text.split(/\r?\n/);
    const blocks = [];
    let i = 0;

    while (i < lines.length) {
      const line = lines[i];
      if (!line.trim()) { i++; continue; }

      // Custom interactive widget shortcode {{name}}
      const wm = line.trim().match(/^\{\{([a-z0-9-]+)\}\}$/);
      if (wm) {
        blocks.push({ type: "widget", name: wm[1], startLine: i + 1, endLine: i + 1, excerpt: wm[1] });
        i++; continue;
      }

      // Handwritten margin scribble //scribble ...
      if (line.startsWith("//scribble ")) {
        blocks.push({ type: "scribble", text: line.slice(11), startLine: i + 1, endLine: i + 1, excerpt: line.slice(11) });
        i++; continue;
      }

      // Fenced code / mermaid block
      const fm = line.match(/^```(\w*)/);
      if (fm) {
        const lang = fm[1].toLowerCase();
        const start = i + 1;
        i++;
        const buf = [];
        while (i < lines.length && !lines[i].startsWith("```")) {
          buf.push(lines[i]);
          i++;
        }
        i++;
        blocks.push({ type: lang === "mermaid" ? "mermaid" : "code", lang, code: buf.join("\n"), startLine: start, endLine: i, excerpt: `${lang || "code"} block` });
        continue;
      }

      // Headings
      const hm = line.match(/^(#{1,3})\s+(.+)$/);
      if (hm) {
        blocks.push({ type: "heading", level: hm[1].length, text: hm[2], startLine: i + 1, endLine: i + 1, excerpt: hm[2] });
        i++; continue;
      }

      // Blockquote / GitHub Alert
      if (line.startsWith(">")) {
        const start = i + 1;
        const buf = [];
        while (i < lines.length && lines[i].startsWith(">")) {
          buf.push(lines[i].replace(/^>\s?/, ""));
          i++;
        }
        let alertKind = "";
        const am = buf[0]?.match(/^\[!(TIP|WARNING|NOTE|IMPORTANT|CAUTION)\]$/i);
        if (am) { alertKind = am[1].toLowerCase(); buf.shift(); }
        blocks.push({ type: "quote", alertKind, text: buf.join(" "), startLine: start, endLine: i, excerpt: buf.join(" ").slice(0, 64) });
        continue;
      }

      // GFM Table
      if (line.includes("|") && lines[i + 1]?.match(/^\s*\|?[\s:-]+\|/)) {
        const start = i + 1;
        const parseRow = (r) => r.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());
        const headers = parseRow(line);
        i += 2;
        const rows = [];
        while (i < lines.length && lines[i].includes("|") && lines[i].trim()) {
          rows.push(parseRow(lines[i]));
          i++;
        }
        blocks.push({ type: "table", headers, rows, startLine: start, endLine: i, excerpt: headers.join(" / ") });
        continue;
      }

      // Task list or bullet/ordered list
      if (/^(\s*[-*]\s+\[[ xX]\]|\s*[-*]\s+|\s*\d+\.\s+)/.test(line)) {
        const start = i + 1;
        const items = [];
        const isTask = /^\s*[-*]\s+\[[ xX]\]/.test(line);
        const isOrdered = /^\s*\d+\.\s+/.test(line);
        while (i < lines.length && /^(\s*[-*]\s+|\s*\d+\.\s+)/.test(lines[i])) {
          const tm = lines[i].match(/^\s*[-*]\s+\[([ xX])\]\s+(.*)$/);
          if (tm) {
            items.push({ lineIdx: i, checked: tm[1].toLowerCase() === "x", text: tm[2] });
          } else {
            items.push({ lineIdx: i, checked: null, text: lines[i].replace(/^\s*(?:[-*]|\d+\.)\s+/, "") });
          }
          i++;
        }
        blocks.push({ type: isTask ? "tasks" : isOrdered ? "ol" : "ul", items, startLine: start, endLine: i, excerpt: items[0]?.text.slice(0, 60) || "list" });
        continue;
      }

      // Paragraph
      const start = i + 1;
      const pLines = [];
      while (i < lines.length && lines[i].trim() && !/^(#{1,3}\s|```|>|\{\{|\/\/scribble\s|\s*[-*]\s|\s*\d+\.\s)/.test(lines[i])) {
        pLines.push(lines[i]);
        i++;
      }
      const pText = pLines.join(" ");
      blocks.push({ type: "p", text: pText, startLine: start, endLine: i, excerpt: pText.slice(0, 64) });
    }
    return blocks;
  }

  /* ----------------------------------------------------------------
     MAIN WORKBENCH CONTROLLER (index.html)
     ---------------------------------------------------------------- */
  function initWorkbench() {
    const shell = document.querySelector("[data-app-shell]");
    if (!shell) return;

    const files = {};
    for (const [k, v] of Object.entries(INITIAL_FILES)) {
      files[k] = { ...v, dirty: false };
    }

    const state = {
      activeFile: "README.md",
      mode: "styled", // styled | raw | split
      chrome: "full", // full | minimal | zen
      reviewOn: false,
      searchQuery: "",
      notes: new Map(), // `${file}:${blockId}` -> { block_id, start_line, end_line, excerpt, comment }
      openNoteKey: null,
    };

    const tabStrip = shell.querySelector("[data-tab-strip]");
    const fileList = shell.querySelector("[data-file-list]");
    const outlineList = shell.querySelector("[data-outline-list]");
    const workspace = shell.querySelector("[data-workspace]");
    const styledCol = shell.querySelector("[data-prose-col]");
    const rawEditor = shell.querySelector("[data-raw-editor]");
    const rawMeta = shell.querySelector("[data-raw-meta]");
    const splitter = shell.querySelector("[data-splitter]");
    const styledPane = shell.querySelector(".pane-styled");
    const rawPane = shell.querySelector(".pane-raw");
    const themePopover = shell.querySelector("[data-theme-popover]");
    const searchStrip = shell.querySelector("[data-search-strip]");
    const searchInput = shell.querySelector("[data-search-input]");
    const searchCountEl = shell.querySelector("[data-search-count]");
    const drawerBackdrop = shell.querySelector("[data-drawer-backdrop]");
    const noteCountEl = shell.querySelector("[data-review-count]");
    const statusMode = shell.querySelector("[data-status-mode]");
    const statusFile = shell.querySelector("[data-status-file]");
    const mobileModeLabel = shell.querySelector("[data-mobile-mode-label]");

    // Match real kerf: both drawers start tucked away (press f or o anytime!)
    shell.classList.add("hide-files", "hide-outline");

    function isMobileViewport() {
      return window.innerWidth <= 860;
    }

    function syncDrawers() {
      const filesOpen = !shell.classList.contains("hide-files");
      const outlineOpen = !shell.classList.contains("hide-outline");
      shell.querySelectorAll("[data-toggle-files]").forEach((b) => {
        b.setAttribute("aria-expanded", String(filesOpen));
        b.classList.toggle("active", filesOpen);
      });
      shell.querySelectorAll("[data-toggle-outline]").forEach((b) => {
        b.setAttribute("aria-expanded", String(outlineOpen));
        b.classList.toggle("active", outlineOpen);
      });
      if (drawerBackdrop) {
        drawerBackdrop.classList.toggle("open", isMobileViewport() && (filesOpen || outlineOpen));
      }
    }

    function closeDrawers() {
      shell.classList.add("hide-files", "hide-outline");
      syncDrawers();
    }

    function toggleFilesDrawer() {
      const willOpen = shell.classList.contains("hide-files");
      shell.classList.toggle("hide-files", !willOpen);
      if (willOpen && isMobileViewport()) shell.classList.add("hide-outline");
      syncDrawers();
    }

    function toggleOutlineDrawer() {
      const willOpen = shell.classList.contains("hide-outline");
      shell.classList.toggle("hide-outline", !willOpen);
      if (willOpen && isMobileViewport()) shell.classList.add("hide-files");
      syncDrawers();
    }

    let modalReturnFocus = null;
    function getFocusable(container) {
      return [...container.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])')]
        .filter((el) => el.offsetParent !== null);
    }

    function openModal(modal, focusEl) {
      if (!modal) return;
      modalReturnFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      modal.classList.add("open");
      const target = focusEl || getFocusable(modal)[0];
      if (target) setTimeout(() => target.focus(), 10);
    }

    function closeModal(modal) {
      if (!modal || !modal.classList.contains("open")) return;
      modal.classList.remove("open");
      if (modalReturnFocus && typeof modalReturnFocus.focus === "function") {
        modalReturnFocus.focus();
      }
      modalReturnFocus = null;
    }

    function activeOpenModal() {
      return [palModal, helpModal, revModal, elecModal].find((m) => m && m.classList.contains("open")) || null;
    }

    function openFile(name, opts = {}) {
      if (!files[name]) return;
      state.activeFile = name;
      state.openNoteKey = null;
      if (files[name].autoReview && !opts.keepReview) {
        setReview(true, true);
      }
      renderChrome();
      syncRawFromFile();
      renderStyled();
      if (styledPane) styledPane.scrollTop = 0;
      const slug = name.replace(".md", "").toLowerCase();
      if (location.hash !== `#${slug}` && !opts.noHash) {
        history.replaceState(null, "", `#${slug}`);
      }
    }

    function setMode(mode) {
      state.mode = mode;
      workspace.dataset.mode = mode;
      shell.querySelectorAll("[data-mode-btn]").forEach((b) => {
        const active = b.dataset.modeBtn === mode;
        b.classList.toggle("active", active);
        b.setAttribute("aria-pressed", String(active));
      });
      if (statusMode) statusMode.textContent = mode;
      if (mobileModeLabel) {
        const labels = { styled: "Styled", raw: "Raw", split: "Split" };
        mobileModeLabel.textContent = labels[mode] || mode;
      }
      if (splitter) {
        splitter.setAttribute("aria-orientation", isMobileViewport() ? "horizontal" : "vertical");
      }
      if (mode !== "styled") syncRawFromFile();
    }

    function cycleMode() {
      const order = ["styled", "split", "raw"];
      setMode(order[(order.indexOf(state.mode) + 1) % order.length]);
      showToast(`view -> ${state.mode}`);
    }

    function cycleChrome() {
      const order = ["full", "minimal", "zen"];
      state.chrome = order[(order.indexOf(state.chrome) + 1) % order.length];
      shell.dataset.chrome = state.chrome;
      showToast(`chrome -> ${state.chrome}`);
    }

    function setReview(on, silent) {
      state.reviewOn = on;
      shell.classList.toggle("review-on", on);
      shell.querySelectorAll("[data-toggle-review]").forEach((b) => {
        b.classList.toggle("active", on);
        b.setAttribute("aria-pressed", String(on));
      });
      updateNoteCount();
      if (!silent) showToast(on ? "--review mode ON (click + note on any block)" : "--review mode off");
    }

    function updateNoteCount() {
      const fileNotes = getNotesForActive();
      if (noteCountEl) {
        noteCountEl.textContent = `${fileNotes.length} note${fileNotes.length === 1 ? "" : "s"}`;
      }
    }

    function getNotesForActive() {
      const prefix = `${state.activeFile}:`;
      const out = [];
      for (const [k, v] of state.notes.entries()) {
        if (k.startsWith(prefix)) out.push(v);
      }
      return out.sort((a, b) => a.start_line - b.start_line);
    }

    function renderChrome() {
      // Tabs
      tabStrip.innerHTML = "";
      const names = Object.keys(files);
      names.forEach((name, idx) => {
        const active = name === state.activeFile;
        const btn = document.createElement("button");
        btn.className = "doc-tab";
        btn.type = "button";
        btn.setAttribute("role", "tab");
        btn.setAttribute("aria-selected", String(active));
        btn.tabIndex = active ? 0 : -1;
        btn.innerHTML = `${esc(name)}${files[name].dirty ? '<span class="dot-dirty" title="edited live" aria-label="modified"></span>' : ""}`;
        btn.addEventListener("click", () => openFile(name));
        btn.addEventListener("keydown", (e) => {
          if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
            e.preventDefault();
            const next = (idx + (e.key === "ArrowRight" ? 1 : -1) + names.length) % names.length;
            openFile(names[next]);
            tabStrip.children[next]?.focus();
          }
        });
        tabStrip.appendChild(btn);
        if (active && isMobileViewport()) {
          requestAnimationFrame(() => btn.scrollIntoView({ inline: "nearest", block: "nearest" }));
        }
      });
      // Sidebar file list
      fileList.innerHTML = "";
      for (const [name, f] of Object.entries(files)) {
        const active = name === state.activeFile;
        const btn = document.createElement("button");
        btn.className = `file-item${active ? " active" : ""}`;
        btn.type = "button";
        if (active) btn.setAttribute("aria-current", "page");
        btn.innerHTML = `<span>${esc(name)}</span><span class="file-tag">${esc(f.tag)}</span>`;
        btn.addEventListener("click", () => {
          openFile(name);
          if (isMobileViewport()) closeDrawers();
        });
        fileList.appendChild(btn);
      }
      if (statusFile) statusFile.textContent = state.activeFile;
    }

    function syncRawFromFile() {
      const content = files[state.activeFile].content;
      if (rawEditor.value !== content) rawEditor.value = content;
      const lineCount = content.split(/\r?\n/).length;
      if (rawMeta) rawMeta.textContent = `${state.activeFile} · ${lineCount} lines · live editable`;
    }

    function renderStyled() {
      const md = files[state.activeFile].content;
      const blocks = parseMarkdownBlocks(md);
      styledCol.innerHTML = "";
      outlineList.innerHTML = "";

      blocks.forEach((b, idx) => {
        const blockId = idx + 1;
        const noteKey = `${state.activeFile}:${blockId}`;
        const existingNote = state.notes.get(noteKey);

        const wrap = document.createElement("div");
        wrap.className = `md-block${existingNote ? " has-note" : ""}${b.type === "code" ? " is-code" : ""}`;
        wrap.dataset.blockId = String(blockId);

        if (b.type === "heading") {
          const id = `h-${blockId}`;
          wrap.id = id;
          const tag = `h${b.level}`;
          const hEl = document.createElement(tag);
          hEl.className = `md-h${b.level}`;
          if (b.level === 1 && state.activeFile === "README.md") {
            hEl.innerHTML = `<img class="inline-logo" src="assets/icon.png" alt="kerf icon"><span>${formatInline(b.text, state.searchQuery)}</span>`;
          } else {
            hEl.innerHTML = formatInline(b.text, state.searchQuery);
          }
          wrap.appendChild(hEl);

          const olBtn = document.createElement("button");
          olBtn.className = `outline-link h${b.level}`;
          olBtn.type = "button";
          olBtn.textContent = b.text;
          olBtn.addEventListener("click", () => {
            wrap.scrollIntoView({ behavior: prefersReducedMotion() ? "auto" : "smooth", block: "start" });
            if (isMobileViewport()) closeDrawers();
          });
          outlineList.appendChild(olBtn);
        } else if (b.type === "scribble") {
          const div = document.createElement("div");
          div.className = "scribble-aside";
          div.textContent = b.text;
          wrap.appendChild(div);
        } else if (b.type === "p") {
          const p = document.createElement("p");
          p.className = "md-p";
          p.innerHTML = formatInline(b.text, state.searchQuery);
          wrap.appendChild(p);
        } else if (b.type === "quote") {
          const q = document.createElement("div");
          q.className = `md-quote ${b.alertKind}`;
          q.innerHTML = `${b.alertKind ? `<span class="md-quote-title">${esc(b.alertKind)}</span>` : ""}${formatInline(b.text, state.searchQuery)}`;
          wrap.appendChild(q);
        } else if (b.type === "code") {
          const pre = document.createElement("pre");
          pre.className = "md-pre";
          pre.innerHTML = `${b.lang ? `<span class="lang-tag">${esc(b.lang)}</span>` : ""}<code>${esc(b.code)}</code>`;
          const cbtn = document.createElement("button");
          cbtn.className = "copy-mini";
          cbtn.type = "button";
          cbtn.textContent = "Copy";
          cbtn.setAttribute("aria-label", `Copy ${b.lang || "code"} snippet`);
          cbtn.addEventListener("click", async () => {
            try { await navigator.clipboard.writeText(b.code); cbtn.textContent = "Copied!"; showToast("copied code"); } catch {}
            setTimeout(() => (cbtn.textContent = "Copy"), 1400);
          });
          pre.appendChild(cbtn);
          wrap.appendChild(pre);
        } else if (b.type === "mermaid") {
          const box = document.createElement("div");
          box.className = "widget-box";
          box.innerHTML = `<div class="widget-head"><span>mermaid · pure-Go GPU style</span><span>live SVG</span></div>
            <div class="widget-body"><div class="mermaid-svg-host">${renderMermaidSVG(b.code)}</div></div>`;
          wrap.appendChild(box);
        } else if (b.type === "table") {
          const tw = document.createElement("div");
          tw.className = "md-table-wrap";
          const ths = b.headers.map((h) => `<th>${formatInline(h, state.searchQuery)}</th>`).join("");
          const trs = b.rows.map((r) => `<tr>${r.map((c) => `<td>${formatInline(c, state.searchQuery)}</td>`).join("")}</tr>`).join("");
          tw.innerHTML = `<table class="md-table"><thead><tr>${ths}</tr></thead><tbody>${trs}</tbody></table>`;
          wrap.appendChild(tw);
        } else if (b.type === "tasks") {
          const ul = document.createElement("ul");
          ul.className = "md-tasks";
          b.items.forEach((it) => {
            const li = document.createElement("li");
            if (it.checked) li.className = "checked";
            const label = document.createElement("label");
            label.className = "task-label";
            const cb = document.createElement("input");
            cb.type = "checkbox";
            cb.checked = Boolean(it.checked);
            cb.addEventListener("change", () => {
              const allLines = files[state.activeFile].content.split(/\r?\n/);
              allLines[it.lineIdx] = allLines[it.lineIdx].replace(/\[[ xX]\]/, cb.checked ? "[x]" : "[ ]");
              files[state.activeFile].content = allLines.join("\n");
              files[state.activeFile].dirty = true;
              renderChrome();
              syncRawFromFile();
              renderStyled();
              showToast(`flipped line ${it.lineIdx + 1}: ${cb.checked ? "[x]" : "[ ]"}`);
            });
            const sp = document.createElement("span");
            sp.className = "task-text";
            sp.innerHTML = formatInline(it.text, state.searchQuery);
            label.append(cb, sp);
            li.appendChild(label);
            ul.appendChild(li);
          });
          wrap.appendChild(ul);
        } else if (b.type === "ul" || b.type === "ol") {
          const listEl = document.createElement(b.type);
          listEl.className = "md-list";
          b.items.forEach((it) => {
            const li = document.createElement("li");
            li.innerHTML = formatInline(it.text, state.searchQuery);
            listEl.appendChild(li);
          });
          wrap.appendChild(listEl);
        } else if (b.type === "widget") {
          wrap.appendChild(buildWidget(b.name));
        }

        // Inline --review comment button & editor for non-widget blocks
        if (b.type !== "widget" && b.type !== "scribble") {
          const nbtn = document.createElement("button");
          nbtn.className = "block-note-btn";
          nbtn.type = "button";
          nbtn.textContent = existingNote ? "edit note" : "+ note";
          nbtn.addEventListener("click", () => {
            state.openNoteKey = state.openNoteKey === noteKey ? null : noteKey;
            renderStyled();
          });
          wrap.appendChild(nbtn);

          if (existingNote) {
            const line = document.createElement("div");
            line.className = "note-saved-line";
            line.textContent = `L${existingNote.start_line}–L${existingNote.end_line}: "${existingNote.comment}"`;
            wrap.appendChild(line);
          }

          if (state.openNoteKey === noteKey) {
            const pop = document.createElement("div");
            pop.className = "note-popover";
            const inp = document.createElement("input");
            inp.type = "text";
            inp.value = existingNote?.comment || "";
            inp.setAttribute("aria-label", `Review note for lines ${b.startLine} to ${b.endLine}`);
            inp.placeholder = `Attach comment to L${b.startLine}–L${b.endLine}...`;
            const save = (txt) => {
              const clean = txt.trim();
              if (clean) {
                state.notes.set(noteKey, {
                  block_id: blockId,
                  start_line: b.startLine,
                  end_line: b.endLine,
                  excerpt: b.excerpt,
                  comment: clean,
                });
              } else {
                state.notes.delete(noteKey);
              }
              state.openNoteKey = null;
              updateNoteCount();
              renderStyled();
            };
            const row = document.createElement("div");
            row.className = "note-chips";
            ["absolutely not", "keep socket 0600", "ship it!!"].forEach((preset) => {
              const pbtn = document.createElement("button");
              pbtn.className = "chip-btn";
              pbtn.type = "button";
              pbtn.textContent = preset;
              pbtn.addEventListener("click", () => save(preset));
              row.appendChild(pbtn);
            });
            const ok = document.createElement("button");
            ok.className = "rbtn approve";
            ok.type = "button";
            ok.style.marginLeft = "auto";
            ok.textContent = "Save";
            ok.addEventListener("click", () => save(inp.value));
            row.appendChild(ok);
            inp.addEventListener("keydown", (e) => {
              if (e.key === "Enter") { e.preventDefault(); save(inp.value); }
              if (e.key === "Escape") { state.openNoteKey = null; renderStyled(); }
            });
            pop.append(inp, row);
            wrap.appendChild(pop);
            setTimeout(() => inp.focus(), 10);
          }
        }

        styledCol.appendChild(wrap);
      });

      if (searchCountEl) {
        if (!state.searchQuery) {
          searchCountEl.textContent = "";
        } else {
          const hits = styledCol.querySelectorAll("mark.search-match").length;
          searchCountEl.textContent = `${hits} match${hits === 1 ? "" : "es"}`;
        }
      }
    }

    /* ------------------------------------------------------------
       INTERACTIVE WIDGETS MOUNTED DIRECTLY INSIDE THE MARKDOWN!
       ------------------------------------------------------------ */
    function buildWidget(name) {
      if (name === "ctas") {
        const dl = isMobileDevice() ? DOWNLOADS.mobile : (DOWNLOADS[activeOS] || DOWNLOADS.windows);
        const div = document.createElement("div");
        div.className = "cta-strip";
        div.innerHTML = `
          <a class="btn primary" data-os-download href="${dl.url}"><span data-os-label>${dl.label}</span>${latestVersion ? ` (${latestVersion})` : ""}</a>
          <button class="btn" type="button" data-w-split>Edit live in Split view (3)</button>
          <button class="btn" type="button" data-w-review>Roast an AI plan (--review)</button>
          <button class="btn" type="button" data-w-race>Race Electron</button>
        `;
        div.querySelector("[data-w-split]").addEventListener("click", () => {
          setMode("split");
          showToast(isMobileViewport() ? "Split mode! Drag the divider or edit below" : "Split mode! Type anything in the right pane →");
        });
        div.querySelector("[data-w-review]").addEventListener("click", () => openFile("AGENTS.md"));
        div.querySelector("[data-w-race]").addEventListener("click", () => openFile("SPEED.md"));
        return div;
      }

      if (name === "video") {
        const box = document.createElement("div");
        box.className = "widget-box";
        const autoAttr = prefersReducedMotion() ? "" : "autoplay";
        box.innerHTML = `
          <div class="widget-head">
            <span>kerf-demo.mp4 · 30s unedited capture of the real Go + Gio app</span>
            <span>731 KB</span>
          </div>
          <video class="video-player" src="assets/kerf-demo.mp4" ${autoAttr} muted loop playsinline controls preload="metadata" aria-label="30-second demo capture of kerf desktop app"></video>
        `;
        return box;
      }

      if (name === "race") {
        const box = document.createElement("div");
        box.className = "widget-box";
        box.innerHTML = `
          <div class="widget-head">
            <span>Time to first rendered frame (proportional real-time!)</span>
            <div style="display:flex;gap:6px">
              <button class="chip-btn" type="button" data-close-gag>Try fake Electron icon</button>
              <button class="rbtn approve" type="button" data-run-race>Run Race ↻</button>
            </div>
          </div>
          <div class="widget-body">
            <div class="race-list">
              <div class="race-row"><div class="race-name">kerf --reuse</div><div class="race-track"><div class="race-fill warm" data-rb="warm"></div></div><div class="race-ms" data-rt="warm">15 ms</div></div>
              <div class="race-row"><div class="race-name">kerf (cold)</div><div class="race-track"><div class="race-fill cold" data-rb="cold"></div></div><div class="race-ms" data-rt="cold">150 ms</div></div>
              <div class="race-row"><div class="race-name">WebView app</div><div class="race-track"><div class="race-fill web" data-rb="web"></div></div><div class="race-ms" data-rt="web">340 ms</div></div>
              <div class="race-row"><div class="race-name">Electron app</div><div class="race-track"><div class="race-fill elec" data-rb="elec"></div></div><div class="race-ms" data-rt="elec">950 ms</div></div>
            </div>
          </div>
        `;
        const run = () => {
          const tracks = [
            { k: "warm", ms: 15, done: "~15ms · done before your finger lifted" },
            { k: "cold", ms: 150, done: "~150ms · GPU Frame 1 painted" },
            { k: "web", ms: 340, done: "340ms · waking up WebKit" },
            { k: "elec", ms: 950, done: "950ms · finally rendered 3 lines" },
          ];
          const t0 = performance.now();
          tracks.forEach((tr) => {
            const bar = box.querySelector(`[data-rb="${tr.k}"]`);
            const tm = box.querySelector(`[data-rt="${tr.k}"]`);
            const dur = Math.max(tr.ms * 1.45, 95);
            const tick = (now) => {
              const p = Math.min(1, (now - t0) / dur);
              bar.style.width = `${(p * 100).toFixed(1)}%`;
              if (p >= 1) {
                bar.textContent = tr.done;
                tm.textContent = `${tr.ms} ms`;
              } else {
                tm.textContent = `${Math.round(p * tr.ms)} ms`;
                if (tr.k === "elec") bar.textContent = p < 0.45 ? "booting V8 isolate..." : "allocating 512MB for README.md...";
                requestAnimationFrame(tick);
              }
            };
            requestAnimationFrame(tick);
          });
        };
        box.querySelector("[data-run-race]").addEventListener("click", run);
        box.querySelector("[data-close-gag]").addEventListener("click", closeWindowToDesk);
        setTimeout(run, 80);
        return box;
      }

      if (name === "stream") {
        const box = document.createElement("div");
        box.className = "widget-box";
        box.innerHTML = `
          <div class="widget-head">
            <span>$ coding-agent --stream | kerf - --follow</span>
            <button class="chip-btn" type="button" data-replay-stream>Stream again ↻</button>
          </div>
          <div class="widget-body">
            <div class="stream-log" data-slog></div>
          </div>
        `;
        const log = box.querySelector("[data-slog]");
        const text = [
          "# Streaming Agent Thoughts (before EOF!)\n",
          "Checking diff... oh nice, zero Electron dependencies.\n",
          "- [x] Parsed 18 Markdown blocks in 0.4ms\n",
          "- [x] Laid out Mermaid flowchart on GPU\n",
          "- [x] Waiting for human approval via --review...\n",
          "EOF · total 194 bytes · press Esc to dismiss.",
        ].join("");
        let iv = null;
        const play = () => {
          clearInterval(iv);
          let i = 0;
          log.textContent = "";
          iv = setInterval(() => {
            i += 3;
            log.textContent = text.slice(0, i) + (i < text.length ? "▌" : "");
            log.scrollTop = log.scrollHeight;
            if (i >= text.length) clearInterval(iv);
          }, 22);
        };
        box.querySelector("[data-replay-stream]").addEventListener("click", play);
        play();
        return box;
      }

      if (name === "mermaid-lab") {
        const presets = {
          ram: `pie\n  title Where an Electron MD viewer puts your RAM\n  "Chromium" : 68\n  "V8 Heap" : 21\n  "Regret" : 10\n  "Your 2KB README" : 1`,
          seq: `sequenceDiagram\n  Agent->>Kerf: kerf plan.md --review\n  Kerf->>Human: GPU Frame 1 (~150ms)\n  Human->>Kerf: "needs tests" + Request Changes\n  Kerf-->>Agent: exit 10 + JSON`,
          flow: `flowchart LR\n  MD[Markdown] --> IR[Source IR]\n  IR --> GPU[Gio GPU]\n  GPU --> Fast(Frame 1 ~150ms)\n  IR --> Rev{--review?}\n  Rev -->|JSON| Bot[Agent]`,
        };
        const box = document.createElement("div");
        box.className = "widget-box";
        box.innerHTML = `
          <div class="widget-head"><span>Interactive Mermaid Sandbox</span><span>renders in active theme</span></div>
          <div class="widget-body">
            <div class="mermaid-presets">
              <button class="chip-btn" type="button" data-mp="ram">Pie: Electron's RAM</button>
              <button class="chip-btn" type="button" data-mp="seq">Sequence: Agent Review</button>
              <button class="chip-btn" type="button" data-mp="flow">Flow: How kerf paints</button>
            </div>
            <div class="mermaid-svg-host" data-mhost>${renderMermaidSVG(presets.ram)}</div>
          </div>
        `;
        const host = box.querySelector("[data-mhost]");
        box.querySelectorAll("[data-mp]").forEach((b) => {
          b.addEventListener("click", () => {
            host.innerHTML = renderMermaidSVG(presets[b.dataset.mp]);
            showToast(`rendered ${b.textContent}`);
          });
        });
        return box;
      }

      if (name === "theme-lab") {
        const box = document.createElement("div");
        box.className = "widget-box";
        const btns = THEMES.map(
          (t) => `<button class="swatch-btn" type="button" data-theme-choice="${t.id}" aria-pressed="${t.id === currentTheme()}">
            <span>${t.id}</span>
            <span class="dots">${t.dots.map((d) => `<i style="background:${d}"></i>`).join("")}</span>
          </button>`
        ).join("");
        box.innerHTML = `
          <div class="widget-head"><span>Live Theme &amp; Accent Override Lab</span><span>config.toml preview</span></div>
          <div class="widget-body">
            <div class="swatch-grid">${btns}</div>
            <div class="accent-lab">
              <label for="accentPick">Live <code>theme_overrides.accent</code>:</label>
              <input id="accentPick" type="color" value="${customAccent || "#60a5fa"}">
              <button class="chip-btn" type="button" data-reset-accent>Reset accent</button>
            </div>
            <pre class="md-pre" style="margin-top:12px"><code data-toml-preview>${esc(buildConfigToml(currentTheme(), customAccent))}</code></pre>
          </div>
        `;
        box.querySelectorAll("[data-theme-choice]").forEach((b) => {
          b.addEventListener("click", () => applyTheme(b.dataset.themeChoice));
        });
        box.querySelector("#accentPick").addEventListener("input", (e) => setCustomAccent(e.target.value));
        box.querySelector("[data-reset-accent]").addEventListener("click", () => {
          setCustomAccent("");
          showToast("accent reset to theme default");
        });
        return box;
      }

      if (name === "downloads") {
        const box = document.createElement("div");
        box.className = "cta-strip";
        box.style.margin = "8px 0 14px";
        box.innerHTML = `
          <a class="btn primary" href="${DOWNLOADS.macos.url}">macOS Universal (.dmg)</a>
          <a class="btn primary" href="${DOWNLOADS.windows.url}">Windows (.zip)</a>
          <a class="btn primary" href="${DOWNLOADS.linux.url}">Linux Wayland+X11 (.tar.gz)</a>
          <a class="btn" href="https://github.com/${REPO}/releases" target="_blank" rel="noopener">All Releases &amp; Checksums →</a>
        `;
        return box;
      }

      const fallback = document.createElement("div");
      return fallback;
    }

    /* ------------------------------------------------------------
       LIVE RAW EDITOR -> REAL-TIME STYLED SYNC
       ------------------------------------------------------------ */
    rawEditor.addEventListener("input", () => {
      files[state.activeFile].content = rawEditor.value;
      files[state.activeFile].dirty = true;
      const lines = rawEditor.value.split(/\r?\n/).length;
      if (rawMeta) rawMeta.textContent = `${state.activeFile} · ${lines} lines · live editable`;
      renderStyled();
      renderChrome();
    });

    /* ------------------------------------------------------------
       DRAGGABLE & KEYBOARD-RESIZABLE SAW-KERF SPLITTER
       ------------------------------------------------------------ */
    let dragging = false;
    let splitPct = 54;
    function applySplitPct(pct) {
      splitPct = Math.min(78, Math.max(22, pct));
      styledPane.style.flex = `0 0 ${splitPct.toFixed(1)}%`;
      rawPane.style.flex = `1 1 ${(100 - splitPct).toFixed(1)}%`;
      splitter.setAttribute("aria-valuenow", String(Math.round(splitPct)));
      if (statusMode) statusMode.textContent = `split ${Math.round(splitPct)}% | ${Math.round(100 - splitPct)}%`;
    }
    splitter.addEventListener("pointerdown", (e) => {
      dragging = true;
      splitter.classList.add("dragging");
      splitter.setPointerCapture(e.pointerId);
    });
    splitter.addEventListener("pointermove", (e) => {
      if (!dragging) return;
      const rect = workspace.getBoundingClientRect();
      const vertical = isMobileViewport();
      const pct = vertical
        ? ((e.clientY - rect.top) / rect.height) * 100
        : ((e.clientX - rect.left) / rect.width) * 100;
      applySplitPct(pct);
    });
    const stopDrag = () => {
      dragging = false;
      splitter.classList.remove("dragging");
    };
    splitter.addEventListener("pointerup", stopDrag);
    splitter.addEventListener("pointercancel", stopDrag);
    splitter.addEventListener("keydown", (e) => {
      if (e.key === "ArrowLeft" || e.key === "ArrowUp") {
        e.preventDefault();
        applySplitPct(splitPct - 4);
      } else if (e.key === "ArrowRight" || e.key === "ArrowDown") {
        e.preventDefault();
        applySplitPct(splitPct + 4);
      } else if (e.key === "Home") {
        e.preventDefault();
        applySplitPct(22);
      } else if (e.key === "End") {
        e.preventDefault();
        applySplitPct(78);
      }
    });

    /* ------------------------------------------------------------
       CLOSE TO CARPENTER'S DESKTOP + FAKE ELECTRON GAG
       ------------------------------------------------------------ */
    function closeWindowToDesk() {
      shell.classList.add("closed");
      showToast("Closed kerf. Click an icon on the desk!");
      document.querySelector("[data-reopen-kerf]")?.focus();
    }

    function reopenKerfWindow() {
      const t0 = performance.now();
      shell.classList.remove("closed");
      shell.classList.remove("pop-open");
      void shell.offsetWidth;
      shell.classList.add("pop-open");
      const dt = Math.max(4, Math.round(performance.now() - t0 + 11));
      showToast(`kerf launched in ${dt}ms · 0 splash screens`);
      styledCol?.focus();
    }

    shell.querySelectorAll("[data-tl-close]").forEach((b) => b.addEventListener("click", closeWindowToDesk));
    shell.querySelectorAll("[data-tl-min]").forEach((b) => b.addEventListener("click", closeWindowToDesk));
    shell.querySelectorAll("[data-tl-max]").forEach((b) => b.addEventListener("click", cycleChrome));
    document.querySelector("[data-reopen-kerf]")?.addEventListener("click", reopenKerfWindow);

    // Fake Electron Gag Modal
    const elecModal = document.querySelector("[data-electron-modal]");
    const elecBar = document.querySelector("[data-elec-bar]");
    const elecMsg = document.querySelector("[data-elec-msg]");
    let elecTimers = [];

    function closeElectronGag(reopen = true) {
      elecTimers.forEach(clearTimeout);
      elecTimers = [];
      closeModal(elecModal);
      if (reopen) reopenKerfWindow();
    }

    function openElectronGag() {
      elecTimers.forEach(clearTimeout);
      elecTimers = [];
      openModal(elecModal, elecModal?.querySelector("[data-close-electron-gag]"));
      elecBar.style.width = "8%";
      elecMsg.textContent = "Spawning 4 Chromium renderer processes...";
      elecTimers.push(setTimeout(() => { elecBar.style.width = "31%"; elecMsg.textContent = "Allocating 512 MB RAM to read 14 lines of Markdown..."; }, 650));
      elecTimers.push(setTimeout(() => { elecBar.style.width = "54%"; elecMsg.textContent = "Checking for Electron auto-update (148 MB download)..."; }, 1450));
      elecTimers.push(setTimeout(() => { elecBar.style.width = "63%"; elecMsg.textContent = "Still compiling node_modules/left-pad-enterprise..."; }, 2300));
    }

    document.querySelector("[data-open-electron-gag]")?.addEventListener("click", openElectronGag);
    document.querySelectorAll("[data-close-electron-gag]").forEach((b) => {
      b.addEventListener("click", () => closeElectronGag(true));
    });
    elecModal?.addEventListener("click", (e) => { if (e.target === elecModal) closeElectronGag(true); });

    /* ------------------------------------------------------------
       REVIEW DECISION MODAL (Approve / Request Changes JSON)
       ------------------------------------------------------------ */
    const revModal = document.querySelector("[data-review-modal]");
    const revTitle = document.querySelector("[data-review-modal-title]");
    const revCode = document.querySelector("[data-review-modal-json]");

    function finishReview(decision, ev) {
      const approved = decision === "approved";
      const exitCode = approved ? 0 : 10;
      const payload = {
        decision,
        approved,
        file: state.activeFile,
        comments: getNotesForActive(),
      };
      revTitle.textContent = `exit ${exitCode} · ${decision}`;
      revTitle.style.color = approved ? "var(--tip)" : "var(--warning)";
      revCode.textContent = JSON.stringify(payload, null, 2);
      openModal(revModal, revModal?.querySelector("[data-close-review-modal]"));
      if (approved && ev) {
        const r = ev.currentTarget.getBoundingClientRect();
        burstSparks(r.left + r.width / 2, r.top + r.height / 2);
      }
    }

    shell.querySelector("[data-review-approve]")?.addEventListener("click", (e) => finishReview("approved", e));
    shell.querySelector("[data-review-changes]")?.addEventListener("click", (e) => finishReview("changes_requested", e));
    shell.querySelector("[data-review-exit]")?.addEventListener("click", () => setReview(false));
    revModal?.addEventListener("click", (e) => { if (e.target === revModal) closeModal(revModal); });
    document.querySelector("[data-close-review-modal]")?.addEventListener("click", () => closeModal(revModal));

    /* ------------------------------------------------------------
       ? KEYBOARD SHORTCUTS MODAL
       ------------------------------------------------------------ */
    const helpModal = document.querySelector("[data-help-modal]");
    function toggleHelpModal() {
      if (!helpModal) return;
      if (helpModal.classList.contains("open")) {
        closeModal(helpModal);
      } else {
        closeModal(palModal);
        openModal(helpModal, helpModal.querySelector("[data-close-help-modal]"));
      }
    }
    document.querySelectorAll("[data-open-help]").forEach((b) => b.addEventListener("click", toggleHelpModal));
    document.querySelectorAll("[data-close-help-modal]").forEach((b) => b.addEventListener("click", () => closeModal(helpModal)));
    helpModal?.addEventListener("click", (e) => { if (e.target === helpModal) closeModal(helpModal); });

    /* ------------------------------------------------------------
       THEME POPOVER, DRAWERS, SEARCH, MODE BUTTONS
       ------------------------------------------------------------ */
    themePopover.innerHTML = THEMES.map(
      (t) => `<button class="swatch-btn" type="button" role="menuitemradio" data-theme-choice="${t.id}" aria-checked="${t.id === currentTheme()}">
        <span>${t.id}</span>
        <span class="dots" aria-hidden="true">${t.dots.map((d) => `<i style="background:${d}"></i>`).join("")}</span>
      </button>`
    ).join("");

    function setThemePopover(open) {
      themePopover.classList.toggle("open", open);
      shell.querySelectorAll("[data-toggle-theme]").forEach((b) => {
        b.setAttribute("aria-expanded", String(open));
      });
      if (open) {
        const activeBtn = themePopover.querySelector('[aria-checked="true"]') || themePopover.querySelector("button");
        activeBtn?.focus();
      }
    }

    themePopover.querySelectorAll("[data-theme-choice]").forEach((b) => {
      b.addEventListener("click", () => {
        applyTheme(b.dataset.themeChoice);
        setThemePopover(false);
      });
    });

    themePopover.addEventListener("keydown", (e) => {
      const items = [...themePopover.querySelectorAll("button")];
      const idx = items.indexOf(document.activeElement);
      if (e.key === "Escape") {
        e.preventDefault();
        setThemePopover(false);
        shell.querySelector("[data-toggle-theme]")?.focus();
      } else if (e.key === "ArrowDown") {
        e.preventDefault();
        items[(idx + 1) % items.length]?.focus();
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        items[(idx - 1 + items.length) % items.length]?.focus();
      }
    });

    shell.querySelectorAll("[data-toggle-theme]").forEach((b) => {
      b.addEventListener("click", (e) => {
        e.stopPropagation();
        setThemePopover(!themePopover.classList.contains("open"));
      });
    });
    document.addEventListener("click", (e) => {
      if (themePopover.classList.contains("open") && !themePopover.contains(e.target)) {
        setThemePopover(false);
      }
    });

    shell.querySelectorAll("[data-toggle-files]").forEach((b) => b.addEventListener("click", toggleFilesDrawer));
    shell.querySelectorAll("[data-toggle-outline]").forEach((b) => b.addEventListener("click", toggleOutlineDrawer));
    shell.querySelectorAll("[data-close-drawers]").forEach((b) => b.addEventListener("click", closeDrawers));
    drawerBackdrop?.addEventListener("click", closeDrawers);
    shell.querySelectorAll("[data-toggle-review]").forEach((b) => b.addEventListener("click", () => setReview(!state.reviewOn)));
    shell.querySelectorAll("[data-cycle-mode]").forEach((b) => b.addEventListener("click", cycleMode));
    shell.querySelector("[data-cycle-chrome]")?.addEventListener("click", cycleChrome);
    shell.querySelector("[data-exit-zen]")?.addEventListener("click", () => {
      state.chrome = "full";
      shell.dataset.chrome = "full";
    });
    shell.querySelectorAll("[data-mode-btn]").forEach((b) => {
      b.addEventListener("click", () => setMode(b.dataset.modeBtn));
    });
    window.addEventListener("resize", () => {
      syncDrawers();
      if (splitter) splitter.setAttribute("aria-orientation", isMobileViewport() ? "horizontal" : "vertical");
    });

    // Search
    function openSearch() {
      searchStrip.classList.add("open");
      shell.querySelectorAll("[data-toggle-search]").forEach((b) => b.setAttribute("aria-expanded", "true"));
      searchInput.focus();
      searchInput.select();
    }
    function closeSearch() {
      searchStrip.classList.remove("open");
      shell.querySelectorAll("[data-toggle-search]").forEach((b) => b.setAttribute("aria-expanded", "false"));
      state.searchQuery = "";
      searchInput.value = "";
      renderStyled();
    }
    shell.querySelectorAll("[data-toggle-search]").forEach((b) => {
      b.addEventListener("click", () => {
        searchStrip.classList.contains("open") ? closeSearch() : openSearch();
      });
    });
    shell.querySelector("[data-close-search]")?.addEventListener("click", closeSearch);
    searchInput?.addEventListener("input", () => {
      state.searchQuery = searchInput.value.trim();
      renderStyled();
    });
    searchInput?.addEventListener("keydown", (e) => { if (e.key === "Escape") closeSearch(); });

    /* ------------------------------------------------------------
       COMMAND PALETTE (⌘K / Ctrl+K)
       ------------------------------------------------------------ */
    const palModal = document.querySelector("[data-palette-modal]");
    const palInput = palModal.querySelector("input");
    const palList = palModal.querySelector("ul");

    const commands = [
      ...Object.keys(files).map((f) => ({ title: `Open ${f}`, meta: "file", run: () => openFile(f) })),
      { title: "View: Styled (1)", meta: "mode", run: () => setMode("styled") },
      { title: "View: Raw Markdown (2)", meta: "mode", run: () => setMode("raw") },
      { title: "View: Live Split Editor (3)", meta: "mode", run: () => setMode("split") },
      { title: "Toggle --review approval mode", meta: "agent", run: () => setReview(!state.reviewOn) },
      { title: "Toggle File Drawer (f)", meta: "layout", run: toggleFilesDrawer },
      { title: "Toggle TOC Outline (o)", meta: "layout", run: toggleOutlineDrawer },
      { title: "Cycle Chrome: Full -> Minimal -> Zen (z)", meta: "layout", run: cycleChrome },
      { title: "Search inside document (/)", meta: "find", run: openSearch },
      { title: "Keyboard shortcuts (?)", meta: "help", run: toggleHelpModal },
      ...THEMES.map((t) => ({ title: `Theme: ${t.id}`, meta: t.dark ? "dark" : "light", run: () => applyTheme(t.id) })),
      { title: "Window chrome: Windows 11", meta: "os", run: () => applyOS("windows") },
      { title: "Window chrome: macOS", meta: "os", run: () => applyOS("macos") },
      { title: "Window chrome: Linux (GNOME)", meta: "os", run: () => applyOS("linux") },
      { title: "Close window & try the fake Electron gag", meta: "fun", run: closeWindowToDesk },
      { title: "Throw GPU confetti everywhere", meta: "fun", run: () => burstSparks(window.innerWidth / 2, window.innerHeight / 3) },
      { title: "Open standalone Agents & CLI doc", meta: "agents.html", run: () => (location.href = "agents.html") },
    ];

    let palFiltered = commands, palIdx = 0;
    function renderPal() {
      const q = palInput.value.trim().toLowerCase();
      palFiltered = q ? commands.filter((c) => `${c.title} ${c.meta}`.toLowerCase().includes(q)) : commands;
      if (palIdx >= palFiltered.length) palIdx = 0;
      palList.innerHTML = "";
      palFiltered.forEach((c, idx) => {
        const li = document.createElement("li");
        li.className = "palette-row";
        li.id = `pal-opt-${idx}`;
        li.setAttribute("role", "option");
        li.setAttribute("aria-selected", String(idx === palIdx));
        li.innerHTML = `<span>${esc(c.title)}</span><small>${esc(c.meta)}</small>`;
        li.addEventListener("mouseenter", () => {
          palIdx = idx;
          [...palList.children].forEach((n, j) => n.setAttribute("aria-selected", String(j === palIdx)));
          palInput.setAttribute("aria-activedescendant", `pal-opt-${palIdx}`);
        });
        li.addEventListener("click", () => { closeModal(palModal); c.run(); });
        palList.appendChild(li);
      });
      if (palFiltered.length > 0) {
        palInput.setAttribute("aria-activedescendant", `pal-opt-${palIdx}`);
      } else {
        palInput.removeAttribute("aria-activedescendant");
      }
    }
    function openPalette() {
      closeModal(helpModal);
      palInput.value = "";
      palIdx = 0;
      renderPal();
      openModal(palModal, palInput);
    }

    document.querySelectorAll("[data-open-palette]").forEach((b) => b.addEventListener("click", openPalette));
    document.querySelectorAll("[data-close-palette]").forEach((b) => b.addEventListener("click", () => closeModal(palModal)));
    palModal.addEventListener("click", (e) => { if (e.target === palModal) closeModal(palModal); });
    palInput.addEventListener("input", () => { palIdx = 0; renderPal(); });
    palInput.addEventListener("keydown", (e) => {
      if (e.key === "Escape") { e.preventDefault(); closeModal(palModal); }
      else if (e.key === "ArrowDown") { e.preventDefault(); palIdx = (palIdx + 1) % Math.max(palFiltered.length, 1); renderPal(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); palIdx = (palIdx - 1 + palFiltered.length) % Math.max(palFiltered.length, 1); renderPal(); }
      else if (e.key === "Enter" && palFiltered[palIdx]) { e.preventDefault(); const cmd = palFiltered[palIdx]; closeModal(palModal); cmd.run(); }
    });

    /* ------------------------------------------------------------
       GLOBAL KEYBOARD SHORTCUTS & MODAL FOCUS TRAP
       ------------------------------------------------------------ */
    document.addEventListener("keydown", (e) => {
      const openM = activeOpenModal();
      if (openM) {
        if (e.key === "Escape") {
          e.preventDefault();
          if (openM === elecModal) closeElectronGag(true);
          else closeModal(openM);
          return;
        }
        if (e.key === "?" && openM === helpModal) {
          e.preventDefault();
          closeModal(helpModal);
          return;
        }
        if (e.key === "Tab") {
          const focusables = getFocusable(openM);
          if (focusables.length > 0) {
            const first = focusables[0];
            const last = focusables[focusables.length - 1];
            if (e.shiftKey && document.activeElement === first) {
              e.preventDefault();
              last.focus();
            } else if (!e.shiftKey && document.activeElement === last) {
              e.preventDefault();
              first.focus();
            }
          }
          return;
        }
      }

      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        palModal.classList.contains("open") ? closeModal(palModal) : openPalette();
        return;
      }
      if (e.key === "Escape") {
        if (themePopover.classList.contains("open")) {
          setThemePopover(false);
          return;
        }
        if (isMobileViewport() && (!shell.classList.contains("hide-files") || !shell.classList.contains("hide-outline"))) {
          closeDrawers();
          return;
        }
      }

      const tag = document.activeElement?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || openM) {
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      const k = e.key;
      const scrollBeh = prefersReducedMotion() ? "auto" : "smooth";
      if (k === "1") setMode("styled");
      else if (k === "2") setMode("raw");
      else if (k === "3") setMode("split");
      else if (k === "f") toggleFilesDrawer();
      else if (k === "o") toggleOutlineDrawer();
      else if (k === "z") cycleChrome();
      else if (k === "t") setThemePopover(!themePopover.classList.contains("open"));
      else if (k === "?") { e.preventDefault(); toggleHelpModal(); }
      else if (k === "/") { e.preventDefault(); openSearch(); }
      else if (k === "j") styledPane.scrollBy({ top: 120, behavior: scrollBeh });
      else if (k === "k") styledPane.scrollBy({ top: -120, behavior: scrollBeh });
    });

    // Hash routing (#agents, #mermaid, #speed, #themes, #download)
    const hashMap = {
      "#readme": "README.md",
      "#agents": "AGENTS.md",
      "#mermaid": "MERMAID.md",
      "#speed": "SPEED.md",
      "#themes": "THEMES.md",
      "#download": "DOWNLOAD.md",
    };
    const startFile = hashMap[location.hash.toLowerCase()] || "README.md";
    openFile(startFile, { noHash: true, keepReview: startFile === "README.md" });
    setMode("styled");
    syncDrawers();
  }

  /* ----------------------------------------------------------------
     SHARED BOOT (Home + agents.html)
     ---------------------------------------------------------------- */
  document.addEventListener("DOMContentLoaded", () => {
    syncThemeUI();
    applyOS(activeOS, true);

    document.querySelectorAll("[data-os-choice]").forEach((b) => {
      b.addEventListener("click", () => applyOS(b.dataset.osChoice));
    });

    // Standalone doc theme button (agents.html)
    document.querySelector("[data-doc-cycle-theme]")?.addEventListener("click", () => {
      const idx = THEMES.findIndex((t) => t.id === currentTheme());
      applyTheme(THEMES[(idx + 1) % THEMES.length].id);
    });

    // Fetch latest release tag
    fetch(`https://api.github.com/repos/${REPO}/releases/latest`)
      .then((r) => (r.ok ? r.json() : null))
      .then((rel) => {
        if (!rel?.tag_name) return;
        latestVersion = `v${rel.tag_name.replace(/^v/, "")}`;
        document.querySelectorAll("[data-latest-version]").forEach((el) => (el.textContent = latestVersion));
      })
      .catch(() => {});

    initWorkbench();
  });
})();
