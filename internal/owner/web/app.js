"use strict";
const $ = (s) => document.querySelector(s),
  base = "/rochain/admin/";
const paths = {
  overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  items: "M12 2 3 7v10l9 5 9-5V7z M3 7l9 5 9-5 M12 12v10 M7 5l9 5",
  holders:
    "M15 21v-2a6 5 0 0 0-12 0v2 M9 3a4 4 0 1 1 0 8 4 4 0 1 1 0-8 M16 4a4 4 0 0 1 0 7 M17 14q5 1 5 7",
  catalog: "M3 6l9-4 9 4-9 4z M3 12l9 4 9-4 M3 17l9 5 9-5",
  activity: "M2 12h5l3-9 4 18 3-9h5",
  audit: "M5 3h14v19l-4-2-3 2-3-2-4 2z M9 8h6 M9 12h6 M9 16h3",
  verify: "M12 2l9 4v6q-1 7-9 10-8-3-9-10V6z M8 12l3 3 5-6",
  logout: "M10 4H4v16h6 M9 12h12 M16 7l5 5-5 5",
  plus: "M12 5v14 M5 12h14",
  close: "M6 6l12 12 M6 18 18 6",
  menu: "M3 5h18 M3 12h18 M3 19h18",
  reload: "M20 11a8 8 0 1 0-2 7 M20 4v7h-7",
  search: "M10 3a7 7 0 1 1 0 14 7 7 0 1 1 0-14 M15 15l6 6",
  arrow: "M4 12h16 M14 6l6 6-6 6",
  right: "M9 6l6 6-6 6",
  copy: "M9 8h11v13H9z M15 5V3H4v13h2",
  lock: "M5 10h14v11H5z M8 10V7a4 4 0 0 1 8 0v3",
};
const icon = (k) =>
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="' +
  paths[k] +
  '"/></svg>';
const ore =
  '<svg viewBox="0 0 40 40" aria-hidden="true"><rect width="40" height="40" rx="9" fill="#e9eff3"/><path fill="#476071" d="M5 25 9 15 20 7 30 12 35 25 23 33 11 31Z"/><path fill="#9eb3c1" d="M9 15 20 7 30 12 19 18Z"/><path fill="#728d9e" d="M5 25 9 15 19 18 16 26Z"/><path fill="#32485a" d="M16 26 19 18 30 12 25 25 23 33Z"/><path fill="#d99561" d="M10 16 14 15 16 18 12 21ZM22 22 26 18 25 24 21 27Z"/></svg>';
document
  .querySelectorAll(".brand")
  .forEach(
    (el) =>
      (el.innerHTML =
        '<svg viewBox="0 0 36 38"><path fill="#68dfbe" d="M18 0 35 9 18 18 1 9z"/><path fill="#31ba9d" d="M1 13l15 8v16L1 29z"/><path fill="#0e927a" d="M35 13 20 21v16l15-8z"/><path fill="#ecfff6" d="M18 5l7 4-7 4-7-4z"/></svg>RoChain'),
  );
const pages = {
  overview: ["Explorer", "Rare item activity across this economy."],
  items: [
    "Item registry",
    "Inspect individual serials, provenance and custody.",
  ],
  holders: ["Holders", "Accounts with at least one held item."],
  catalog: ["Catalog", "Review lifetime supply and edit issuer limits."],
  activity: ["Transactions", "All events, including rejected operations."],
  audit: ["Owner audit", "All changes made through this dashboard."],
};
const esc = (s) =>
  String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
const title = (s) => s.charAt(0).toUpperCase() + s.slice(1);
const date = (t) =>
  new Date(t).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
const pill = (s) =>
  '<span class="pill ' + esc(s) + '">' + esc(title(s)) + "</span>";
const mono = (s) => "<code>" + esc(s) + "</code>";
const short = (s) => (s.length > 16 ? s.slice(0, 7) + "…" + s.slice(-6) : s);
const line = (label, val) =>
  '<div class="line"><span>' + label + "</span><span>" + val + "</span></div>";
const badge = (d) =>
  '<span class="name">' +
  (d.def === "iron_ore" ? ore : icon("items")) +
  "<span>" +
  esc(d.name) +
  "<small>" +
  esc(d.def) +
  "</small></span></span>";
const close =
  '<div class="grow"></div><button class="icon" aria-label="Close" data-close>' +
  icon("close") +
  "</button>";
let deadline = 0;
let token = "",
  data,
  eco = "",
  page = "overview",
  offset = 0,
  records = [],
  active = "",
  cycle = 0,
  busy = false,
  toastTimer;
const nav = $("nav");
nav.innerHTML = Object.keys(pages)
  .map(
    (k) =>
      (k === "activity" ? "<h3>Monitoring</h3>" : "") +
      '<button data-nav="' +
      k +
      '">' +
      icon(k) +
      pages[k][0] +
      "</button>",
  )
  .join("");
for (const k of ["logout", "menu", "reload"]) $("#" + k).innerHTML = icon(k);
$("#verify").innerHTML = icon("verify") + "Verify ledger";
$("#magnify").innerHTML = icon("search");
$("#mint").innerHTML = icon("plus") + "Issue item";
$("#all").innerHTML = "View all " + icon("arrow");
function toast(text) {
  clearTimeout(toastTimer);
  $("#toast").textContent = text;
  $("#toast").hidden = false;
  toastTimer = setTimeout(() => ($("#toast").hidden = true), 5000);
}
function lock() {
  token = "";
  cycle++;
  data = null;
  active = "";
  eco = "";
  records = [];
  document.querySelectorAll("dialog").forEach((d) => {
    d.close();
    d.replaceChildren();
  });
  for (const id of ["rows", "stats", "charts", "economy", "checked", "search"])
    $("#" + id).replaceChildren();
  $("#search").value = "";
  $("#health").textContent = "";
  $("aside").classList.remove("open");
  $("#shell").hidden = true;
  $("#gate").hidden = false;
  $("#toast").hidden = true;
  $("#find").value = "";
  $("#pulse").replaceChildren();
  $("#code").focus();
}
async function api(path, body = {}) {
  const auth = token;
  const r = await fetch(base + path, {
    method: "POST",
    cache: "no-store",
    credentials: "omit",
    headers: {
      "Content-Type": "application/json",
      Authorization: "Bearer " + token,
    },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(12000),
  });
  if (auth !== token) throw Error("Session changed");
  if (r.status === 401) {
    lock();
    throw Error(
      path === "login"
        ? "Check your launch code."
        : "Session ended. Sign in again.",
    );
  }
  if (!r.ok)
    throw Error(
      r.status === 429
        ? "Too many attempts. Wait one minute."
        : r.status === 409
          ? "Change refused. Check the current version, custody and limits."
          : "Ledger unavailable. Retry with the same request.",
    );
  return r.status === 204 ? null : r.json();
}
$("#login").onsubmit = async (ev) => {
  ev.preventDefault();
  $("#error").textContent = "";
  $("#login button").disabled = true;
  try {
    const code = $("#code").value.trim();
    $("#code").value = "";
    token = (await api("login", { code })).token;
    deadline = Date.now() + 1800000;
    const choices = await api("economies");
    if (!choices.length) throw Error("No development economies available.");
    $("#economy").replaceChildren(
      ...choices.map(
        (x) => new Option(x, x),
      ),
    );
    eco = choices[0];
    await refresh(true);
    navigate("overview");
    $("#gate").hidden = true;
    $("#shell").hidden = false;
    drawArt();
  } catch (e) {
    lock();
    $("#error").textContent = e.message;
  } finally {
    $("#login button").disabled = false;
  }
};
$("#logout").onclick = async () => {
  try {
    await api("logout");
  } finally {
    lock();
  }
};
$("#menu").onclick = () => $("aside").classList.toggle("open");
$("main").addEventListener("click", (e) => {
  if (!e.target.closest("#menu")) $("aside").classList.remove("open");
});
$("#economy").onchange = async (e) => {
  eco = e.target.value;
  active = "";
  $("#checked").textContent = "";
  $("#shell").hidden = true;
  try {
    await refresh(true);
    navigate("overview");
    $("#shell").hidden = false;
  } catch {
    lock();
    $("#error").textContent = "Unable to open economy.";
  }
};
$("#verify").onclick = async () => {
  $("#verify").disabled = true;
  $("#checked").textContent = "Checking supply and balances…";
  const selected = eco;
  try {
    await api("check", { economy: eco });
    if (eco === selected)
      $("#checked").textContent =
        "Verified · " + new Date().toLocaleTimeString();
  } catch {
    if (eco === selected)
      $("#checked").textContent = "Check failed. Review ledger.";
  } finally {
    $("#verify").disabled = false;
  }
};
function navigate(k, query = "") {
  page = k;
  offset = 0;
  $("#search").value = query;
  $("#filter").value = "";
  $("aside").classList.remove("open");
  nav
    .querySelectorAll("button")
    .forEach((b) => b.classList.toggle("active", b.dataset.nav === k));
  $("#title").textContent = pages[k][0];
  $("#subtitle").textContent = pages[k][1];
  $("#crumb").innerHTML = "Dashboard <span>/</span>" + pages[k][0];
  $("#tabletitle").textContent =
    k === "overview" ? "Latest transactions" : pages[k][0];
  $("#all").hidden = k !== "overview";
  $(".search").hidden = k === "overview";
  $("#filter").hidden = k !== "items";
  $("#search").placeholder =
    k === "items"
      ? "ID, serial or holder"
      : "Search " + pages[k][0].toLowerCase();
  $("#filter").replaceChildren(
    ...["", "held", "quarantined", "burned"].map(
      (v) => new Option(v ? title(v) : "All statuses", v),
    ),
  );
  render();
}
nav.onclick = (e) => {
  const b = e.target.closest("[data-nav]");
  if (b) navigate(b.dataset.nav);
};
$("#all").onclick = () => navigate("activity");
$("#search").oninput = $("#filter").onchange = () => {
  offset = 0;
  table();
};
$("#prev").onclick = () => {
  offset--;
  table();
};
$("#next").onclick = () => {
  offset++;
  table();
};
$("#reload").onclick = () => refresh();
async function refresh(strict = false) {
  const seq = ++cycle;
  try {
    const snapshot = await api("snapshot", { economy: eco, id: active });
    if (seq !== cycle) return;
    data = snapshot;
    $("#health").className = "";
    $("#health").textContent =
      "Live · " + new Date(data.time).toLocaleTimeString();
    $("#define").disabled = !data.catalog.some((x) => x.enabled);
    $("#mint").disabled = !data.catalog.some((x) => x.enabled);
    if (!strict) {
      render();
      if (active && detail.open && !edit.open) {
        const selected = data.items.find((i) => i.id === active);
        if (selected && detail.dataset.snapshot !== JSON.stringify(selected)) {
          show(
            heading("Record changed") +
              '<p>The ledger updated. Reload this item before editing.</p><button data-item="' +
              esc(active) +
              '">Reload item</button>',
          );
        }
      }
    }
  } catch (e) {
    if (strict) throw e;
    if (seq === cycle) {
      $("#health").className = "off";
      $("#health").textContent = "Offline · stale";
      $("#mint").disabled = true;
    }
  }
}
function checkExpiry() {
  if (token && Date.now() >= deadline) {
    lock();
    $("#error").textContent = "Session expired. Enter your launch code again.";
  }
}
document.addEventListener("visibilitychange", checkExpiry);
setInterval(checkExpiry, 1000);
setInterval(() => {
  if (
    token &&
    eco &&
    !document.hidden &&
    !busy &&
    !$("#edit").open &&
    !$("#gate").hidden
  )
    refresh();
}, 5000);
const eventButton = (e, t) =>
  e
    ? '<button class="link" data-event="' +
      esc(e.hash) +
      '">' +
      esc(t || short(e.hash)) +
      "</button>"
    : "";
function eventLabel(x) {
  return x.edit === "reverse"
    ? "Reversal"
    : {
        "asset.mint": "Mint",
        "asset.burn": "Burn",
        "asset.quarantine": "Quarantine",
        "owner.record": "Record",
        "asset.transfer": "Transfer",
      }[x.action] || x.action;
}
function render() {
  if (!data) return;
  const home = page === "overview";
  for (let id of ["hero", "stats", "charts", "pulse"])
    $("#" + id).hidden = !home;
  $(".heading").hidden = home;
  $("#columns").classList.toggle("split", home);
  if (home) {
    const held = data.items.filter((i) => i.custody === "held");
    $("#stats").innerHTML = [
      ["activity", "Transactions", new Set(data.events.map((x) => x.tx)).size],
      ["items", "Items minted", data.items.length],
      ["holders", "Active holders", new Set(held.map((i) => i.holder)).size],
      ["catalog", "Ledger streams", data.streams.length],
    ]
      .map(
        ([k, t, n]) =>
          "<div>" +
          icon(k) +
          "<span>" +
          t +
          "</span><strong>" +
          n.toLocaleString() +
          "</strong></div>",
      )
      .join("");
    const recent = data.events.slice(0, 7);
    $("#charts").innerHTML =
      '<div class="row"><h2>Latest chain events</h2><div class="grow"></div><small>Sequence per stream</small></div><div class="rail">' +
      (recent
        .map(
          (x, i) =>
            '<button data-event="' +
            x.hash +
            '">' +
            icon("items") +
            "<span>#" +
            esc(x.seq) +
            " <small>" +
            esc(eventLabel(x)) +
            "</small></span></button>",
        )
        .join("") ||
        "<p>Waiting for the first ledger event. Issue an item or press Play in Studio.</p>") +
      "</div>";
    const bins = data.hours,
      max = Math.max(1, ...bins.map((b) => b.total));
    $("#pulse").innerHTML =
      '<div class="row"><h2>Network pulse</h2><div class="grow"></div><small>24 hours</small></div><strong>' +
      bins.reduce((a, b) => a + b.total, 0) +
      '</strong> committed events<svg class="hist" viewBox="0 0 288 76">' +
      bins
        .map(
          (b, i) =>
            '<rect x="' +
            i * 12 +
            '" y="' +
            (74 - Math.max(3, (b.total * 70) / max)) +
            '" width="8" height="' +
            Math.max(3, (b.total * 70) / max) +
            '" rx="2" fill="' +
            (b.total ? "#9b86ff" : "#35405c") +
            '"><title>' +
            date(b.at) +
            " · " +
            b.total +
            "</title></rect>",
        )
        .join("") +
      "</svg><h2>Ledger streams</h2>" +
      (data.streams
        .map(
          (s) =>
            '<div class="stream">' +
            eventButton(
              data.events.find((e) => e.hash === s.head),
              s.name,
            ) +
            "<small>" +
            s.published +
            " / " +
            s.height +
            " checkpointed</small></div>",
        )
        .join("") || "<p>No active streams</p>");
  }
  table();
}
function table() {
  if (!data) return;
  let headings, source, cells;
  const items = data.items;
  switch (page) {
    case "items":
      headings = [
        "Item",
        "Serial",
        "Instance ID",
        "Holder",
        "Status",
        "Minted",
        "",
      ];
      source = items.filter(
        (x) => !$("#filter").value || x.custody === $("#filter").value,
      );
      cells = (x) => [
        badge(x),
        mono("#" + x.serial),
        mono(short(x.id)),
        mono(x.holder || "—"),
        pill(x.custody),
        date(x.created),
        icon("right"),
      ];
      break;
    case "holders": {
      const counts = new Map();
      for (const x of items)
        if (x.custody === "held")
          counts.set(x.holder, (counts.get(x.holder) || 0) + 1);
      source = Array.from(counts, ([holder, n]) => ({ holder, n })).sort(
        (a, b) => b.n - a.n,
      );
      headings = ["Roblox user ID", "Held items", ""];
      cells = (x) => [mono(x.holder), x.n, "Inspect items " + icon("right")];
      break;
    }
    case "catalog":
      source = data.catalog;
      headings = [
        "Definition",
        "Revision",
        "In existence",
        "Total minted",
        "Issuer",
        "Allowance used",
        "",
      ];
      cells = (x) => [
        badge(x),
        "v" + esc(x.version),
        esc(x.existing),
        esc(x.cap ? x.issued + " / " + x.cap : x.issued),
        esc(x.issuer),
        esc(
          x.used + (x.allowance == null ? " · Unlimited" : " / " + x.allowance),
        ),
        x.enabled ? "Edit limit " + icon("right") : "Disabled",
      ];
      break;
    case "overview":
    case "activity":
      source = data.events;
      headings = ["Hash", "Action", "Account", "Status", "Time"];
      cells = (x) => [
        mono(short(x.hash)),
        esc(eventLabel(x)),
        mono(x.actor),
        pill(x.status),
        date(x.at),
      ];
      break;
    case "audit":
      source = data.audit;
      headings = ["Edit", "Target", "Reason", "Time", ""];
      cells = (x) => [
        esc(title(x.action)),
        mono(short(x.target)),
        esc(short(x.reason)),
        date(x.at),
        icon("right"),
      ];
      break;
  }
  const query = $("#search").value.trim().toLowerCase(),
    size = page === "overview" ? 5 : 12;
  let matches = source.filter(
    (r) =>
      !query ||
      (query.startsWith("holder:")
        ? r.holder === query.slice(7)
        : query.startsWith("#")
          ? r.serial === query.slice(1)
          : Object.values(r).some((v) =>
              String(v ?? "")
                .toLowerCase()
                .includes(query),
            )),
  );
  const n = matches.length;
  offset = Math.min(Math.max(offset, 0), Math.max(0, Math.ceil(n / size) - 1));
  records = matches.slice(offset * size, (offset + 1) * size);
  $("#rows").innerHTML = n
    ? "<table><thead><tr>" +
      headings.map((h) => "<th>" + h + "</th>").join("") +
      "</tr></thead><tbody>" +
      records
        .map(
          (x, i) =>
            '<tr data-click="' +
            i +
            '" tabindex="0">' +
            cells(x)
              .map((v) => "<td>" + v + "</td>")
              .join("") +
            "</tr>",
        )
        .join("") +
      "</tbody></table>"
    : '<div class="empty">' +
      icon("items") +
      "<b>" +
      (query || $("#filter").value
        ? "No matching records"
        : page === "overview"
          ? "No serialized items yet"
          : "No records yet") +
      "</b><p>" +
      (page === "overview"
        ? "Issue your first item to start tracking ownership."
        : "Records appear here as the ledger changes.") +
      "</p></div>";
  $("#count").textContent = n
    ? offset * size + 1 + "–" + (offset * size + records.length) + " of " + n
    : "0 records";
  $("#prev").disabled = !offset;
  $("#next").disabled = (offset + 1) * size >= n;
}
const detail = $("#detail"),
  edit = $("#edit");
detail.onclose = () => {
  active = "";
};
function heading(t) {
  return '<div class="row"><h2>' + esc(t) + "</h2>" + close + "</div>";
}
function show(html) {
  detail.innerHTML = html;
  if (!detail.open) detail.showModal();
  detail.scrollTop = 0;
}
async function inspect(id) {
  active = id;
  detail.dataset.snapshot = "";
  show(heading("Item record") + "<p>Loading trace…</p>");
  try {
    await refresh(true);
  } catch {
    if (detail.open)
      show(heading("Unavailable") + "<p>Refresh the ledger and try again.</p>");
    return;
  }
  if (!data || active !== id || !detail.open) return;
  const x = data.items.find((i) => i.id === id);
  if (!x) {
    detail.close();
    return;
  }
  let body =
    heading(x.name + " #" + x.serial) +
    "<p>" +
    pill(x.custody) +
    "</p>" +
    line(
      "Instance ID",
      mono(x.id) +
        '<button class="icon" id="copy" title="Copy instance ID">' +
        icon("copy") +
        "</button>",
    ) +
    line("Current holder", mono(x.holder || "—")) +
    line("Original holder", mono(x.original)) +
    line("Version", esc(x.version)) +
    line("Definition", esc(x.def + " · v" + x.edition)) +
    line("Source", mono(x.source + " / " + x.slot)) +
    line("Issuer", esc(x.issuer)) +
    line("Minted", date(x.created)) +
    line("Escrow", esc(x.escrow || "None")) +
    line("Active lease", x.leased ? "Yes" : "No") +
    '<h3>Private item note</h3><p class="note">' +
    esc(x.note || "No note added") +
    '</p><div class="row end"><button id="annotate">Edit note</button>' +
    (x.custody === "held" && !x.escrow && !x.leased
      ? '<button class="danger" id="quarantine">Quarantine</button>'
      : "") +
    "</div>";
  if (data.family.length)
    body +=
      "<h3>Crafting lineage</h3>" +
      data.family
        .map(
          (f) =>
            '<button data-item="' +
            esc(f.parent === id ? f.child : f.parent) +
            '">' +
            (f.parent === id ? "Child " : "Parent ") +
            esc(short(f.parent === id ? f.child : f.parent)) +
            "</button>",
        )
        .join("");
  body +=
    "<h3>Custody history</h3>" +
    data.trace
      .map(
        (r) =>
          '<div class="entry">' +
          esc(r.action) +
          " · " +
          esc(r.actor) +
          (r.action === "asset.transfer" ? " → " + esc(r.destination) : "") +
          "<small>" +
          date(r.at) +
          "</small>" +
          eventButton(r, short(r.op)) +
          "</div>",
      )
      .join("");
  const attached = data.events.filter(
    (e) => e.edit === "record" && e.subject === id,
  );
  if (attached.length)
    body +=
      "<h3>Custom records</h3>" +
      attached
        .map(
          (e) =>
            '<div class="entry">' +
            eventButton(e) +
            "<pre>" +
            esc(e.content) +
            "</pre></div>",
        )
        .join("");
  if (data.edits.length)
    body +=
      "<h3>Owner history</h3>" +
      data.edits
        .map(
          (r) =>
            '<div class="entry">' +
            esc(title(r.action)) +
            " · " +
            esc(r.reason) +
            "<small>" +
            date(r.at) +
            " · " +
            esc(r.value) +
            "</small></div>",
        )
        .join("");
  if (x.custody === "held")
    body += '<button id="addRecord">Add custom data</button>';
  detail.dataset.snapshot = JSON.stringify(x);
  show(body);
  $("#copy").onclick = async () => {
    await navigator.clipboard.writeText(x.id);
    $("#copy").textContent = "Copied";
  };
  if ($("#addRecord")) $("#addRecord").onclick = () => change("record", x);
  $("#annotate").onclick = () => change("annotate", x);
  if ($("#quarantine"))
    $("#quarantine").onclick = () => change("quarantine", x);
}
function select(row) {
  const x = records[Number(row.dataset.click)];
  if (!x) return;
  if (page === "holders") {
    navigate("items", "holder:" + x.holder);
    return;
  }
  if (page === "catalog") {
    if (x.enabled) change("budget", x);
    else toast("Issuer disabled");
    return;
  }
  if (page === "overview" || page === "activity") return transaction(x);
  if (page === "audit") {
    const id = x.id || x.target;
    show(
      heading(title(x.action)) +
        Object.entries(x)
          .filter(([, v]) => v != null)
          .map(([k, v]) => line(title(k), esc(k === "at" ? date(v) : v)))
          .join("") +
        (data.items.some((i) => i.id === id)
          ? '<div class="end row"><button data-item="' +
            esc(id) +
            '">Inspect item</button></div>'
          : ""),
    );
    return;
  }
  inspect(x.id);
}
$("#rows").onclick = (e) => {
  const row = e.target.closest("tr[data-click]");
  if (row) select(row);
};
$("#rows").onkeydown = (e) => {
  if (e.key === "Enter" && e.target.dataset.click) select(e.target);
};
document.addEventListener("click", (e) => {
  const b = e.target.closest("button");
  if (!b) return;
  if (b.hasAttribute("data-close")) {
    e.preventDefault();
    if (!busy) b.closest("dialog").close();
  }
  if (b.dataset.item) inspect(b.dataset.item);
});
$("#mint").onclick = () => change("mint");
edit.oncancel = (e) => {
  if (busy) e.preventDefault();
};
function change(action, x) {
  const ticket = crypto.randomUUID(),
    economy = eco;
  const options = data.catalog.filter((d) => d.enabled);
  const titles = {
    define: "Create item definition",
    reverse: "Reverse issuance",
    record: "Add item data",
    mint: "Issue item",
    annotate: "Edit private note",
    budget: "Edit issuer limit",
    quarantine: "Quarantine item",
  };
  let fields = "";
  if (action === "define")
    fields =
      '<p>New definitions are non-tradable. Add their ID to your game adapter before use.</p><label>Definition ID<input name="def" pattern="[a-zA-Z0-9_\\-]{1,64}" required></label><label>Display name<input name="value" maxlength="100" required></label><label>Lifetime cap (optional)<input name="cap" type="number" min="1" max="9007199254740991" placeholder="No limit"></label><label>Issuer<select name="issuer">' +
      [...new Set(options.map((o) => o.issuer))]
        .map((v) => "<option>" + esc(v) + "</option>")
        .join("") +
      "</select></label>";
  else if (action === "reverse")
    fields =
      '<p class="warning">Permanently burn ' +
      esc(x.name) +
      " #" +
      x.serial +
      " held by " +
      esc(x.holder) +
      '. The original issuance remains visible. This does not restore the lifetime allowance.</p><label>Type REVERSE<input required pattern="REVERSE"></label>';
  else if (action === "record")
    fields =
      "<p>" +
      esc(x.name) +
      " #" +
      x.serial +
      ' · Append a private JSON object. Its digest becomes a permanent ledger event.</p><label>Custom data<textarea rows="5" required maxlength="500" name="value">{"rarity":"rare"}</textarea></label>';
  else if (action === "mint")
    fields =
      '<p>Mint one new serialized item into an account. Issuance uses one unit of the lifetime supply.</p><label>Item and issuer<select name="choice">' +
      options
        .map(
          (d, i) =>
            '<option value="' +
            i +
            '">' +
            esc(
              d.name +
                " · " +
                d.issuer +
                " · " +
                d.used +
                (d.allowance == null ? "" : "/" + d.allowance) +
                " issued",
            ) +
            "</option>",
        )
        .join("") +
      '</select></label><label>Roblox user ID<input name="actor" inputmode="numeric" pattern="[1-9][0-9]{0,18}" required></label>';
  else if (action === "budget")
    fields =
      "<p>" +
      esc(x.name + " · " + x.issuer) +
      "</p><p>Already issued " +
      esc(x.used) +
      ". Lifetime cap " +
      esc(x.cap || "unlimited") +
      ". Set the limit to the used count to pause new issuance." +
      (x.cap ? "" : " Leave blank for unlimited issuance.") +
      '</p><label>New lifetime allowance<input name="value" ' +
      (x.cap ? "required" : 'placeholder="No limit"') +
      ' inputmode="numeric" pattern="[0-9]+" value="' +
      esc(x.allowance) +
      '"></label>';
  else {
    fields = "<p>" + esc(x.name + " #" + x.serial + " · " + x.id) + "</p>";
    if (action === "annotate")
      fields +=
        '<label>Private note<textarea rows="4" maxlength="500" name="value">' +
        esc(x.note) +
        "</textarea></label><small>Previous notes stay in the audit log. Avoid personal information.</small>";
    else
      fields +=
        '<p class="warning">Permanent restriction. The item will disappear from the playable inventory. This version cannot undo quarantine.</p><label>Type the full instance ID to confirm<input name="value" required autocomplete="off"></label>';
  }
  edit.innerHTML =
    "<form>" +
    heading(titles[action]) +
    "<small>Chain · " +
    esc(economy) +
    "</small>" +
    fields +
    '<label>Reason for change<input name="reason" required minlength="3" maxlength="200" autocomplete="off" placeholder="Ticket or reason"></label><p id="message" role="alert" class="warning"></p><div class="end row"><button type="button" data-close>Cancel</button><button class="primary" id="save">Review change</button></div></form>';
  const form = $("dialog#edit form"),
    save = $("#save"),
    msg = $("#message");
  let pending;
  form.onsubmit = async (ev) => {
    ev.preventDefault();
    if (busy) return;
    if (!pending) {
      const f = new FormData(form),
        d = action === "mint" ? options[Number(f.get("choice"))] : x;
      const value =
        action === "reverse"
          ? d.mint
          : f.get("value") ||
            (action === "budget" && !d.cap ? "unlimited" : "");
      if (action === "record") {
        try {
          const v = JSON.parse(value);
          if (
            !v ||
            Array.isArray(v) ||
            typeof v !== "object" ||
            !Object.keys(v).length
          )
            throw Error();
        } catch {
          msg.textContent = "Enter a non-empty JSON object.";
          return;
        }
      }
      if (action === "quarantine" && value !== x.id) {
        msg.textContent = "Instance ID must match.";
        return;
      }
      pending = {
        economy,
        ticket,
        action,
        id: d.id || "",
        definition: f.get("def") || d.def,
        issuer: f.get("issuer") || d.issuer,
        actor: f.get("actor") || d.holder || "",
        version: f.get("cap") || d.version,
        revision: d.revision,
        value,
        reason: f.get("reason"),
      };
      msg.textContent =
        action === "mint"
          ? "Confirm one " + d.name + " for account " + pending.actor + "."
          : "Confirm this change to " +
            (action === "define"
              ? value +
                (pending.version
                  ? " (cap " + pending.version + ")"
                  : " (uncapped)")
              : action === "budget"
                ? d.name + " (issuer limit " + value + ")"
                : d.name) +
            ".";
      form
        .querySelectorAll("input,select,textarea")
        .forEach((n) => (n.disabled = true));
      save.textContent = "Confirm change";
      return;
    }
    busy = true;
    save.disabled = true;
    try {
      const res = await api("change", pending);
      edit.close();
      if (detail.open) detail.close();
      active = "";
      $("#checked").textContent = "";
      await refresh();
      toast("Change recorded · " + short(res.target));
    } catch (e) {
      msg.textContent = e.message;
      save.textContent = "Retry same request";
    } finally {
      busy = false;
      save.disabled = false;
    }
  };
  edit.showModal();
}
function transaction(x) {
  active = "";
  const item = data.items.find((i) => i.id === (x.id || x.subject)),
    prior = data.events.find((e) => e.hash === x.previous),
    next = data.events.find((e) => e.previous === x.hash),
    reverse = data.events.find((e) => e.edit === "reverse" && e.prior === x.op);
  let html =
    heading(eventLabel(x) + " · #" + x.seq) +
    "<p>" +
    pill(x.status) +
    "</p>" +
    line("Stream", esc(x.stream)) +
    line("Event hash", mono(x.hash)) +
    line("Transaction", mono(x.tx)) +
    line("Operation", mono(x.op)) +
    line("Account", mono(x.actor)) +
    line("Recorded", date(x.at)) +
    line("Payload", mono(x.payload)) +
    line("Previous", eventButton(prior) || "Genesis") +
    line("Next", eventButton(next) || "Stream head");
  if (x.code) html += line("Reason", esc(x.code));
  if (x.edit === "record")
    html +=
      line("Data digest", mono(x.prior)) + "<pre>" + esc(x.content) + "</pre>";
  if (x.edit === "reverse")
    html += line(
      "Reverses",
      eventButton(data.events.find((e) => e.op === x.prior)),
    );
  if (reverse) html += line("Reversed by", eventButton(reverse));
  if (item)
    html +=
      '<div class="row end"><button data-item="' +
      esc(item.id) +
      '">' +
      esc(item.name) +
      " #" +
      item.serial +
      " →</button></div>";
  if (x.action === "asset.mint" && x.edit === "mint" && item && !reverse) {
    html +=
      item.custody === "held" &&
      item.holder === x.actor &&
      item.version === "1" &&
      !item.escrow &&
      !item.leased
        ? '<button id="reverse" class="danger">Reverse issuance</button>'
        : "<p>Reversal unavailable after custody changes or while locked.</p>";
  }
  show(html);
  if ($("#reverse")) $("#reverse").onclick = () => change("reverse", item);
}
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-event]");
  if (b) {
    const x = data.events.find((x) => x.hash === b.dataset.event);
    if (x) transaction(x);
  }
});
$("#define").onclick = () => change("define", {});
$("#go").innerHTML = icon("search");
document.addEventListener("keydown", (e) => {
  if (
    e.key === "/" &&
    token &&
    !detail.open &&
    !edit.open &&
    !e.target.matches("input,textarea")
  ) {
    e.preventDefault();
    navigate("overview");
    $("#find").focus();
  }
});
$("#finder").onsubmit = async (e) => {
  e.preventDefault();
  const q = $("#find").value.trim().toLowerCase();
  if (!q) return;
  const choices = Array.from($("#economy").options),
    matches = [];
  active = "";
  show(heading("Searching chains…"));
  try {
    for (const opt of choices) {
      const snap = await api("snapshot", { economy: opt.value });
      for (const [kind, rows] of [
        ["Item", snap.items],
        ["Transaction", snap.events],
        ["Definition", snap.catalog],
      ]) {
        for (const x of rows) {
          const keys =
            kind === "Transaction"
              ? [
                  x.hash,
                  x.actor,
                  x.op,
                  x.tx,
                  x.stream,
                  x.id,
                  x.action,
                  x.content,
                  x.payload,
                  x.subject,
                ]
              : [
                  x.name,
                  x.def,
                  x.id,
                  x.serial && "#" + x.serial,
                  x.holder,
                  x.source,
                  x.note,
                ];
          if (keys.some((k) => k && k.toLowerCase().includes(q)))
            matches.push({ opt, kind, x, exact: keys.includes(q) });
        }
      }
    }
    if (!detail.open) return;
    matches.sort((a, b) => Number(b.exact) - Number(a.exact));
    show(
      heading(matches.length + " results") +
        "<p>All connected chains · " +
        esc(q) +
        "</p>" +
        matches
          .map(
            ({ opt, kind, x }, i) =>
              '<button class="hit" data-hit="' +
              i +
              '">' +
              esc(
                kind === "Transaction"
                  ? eventLabel(x) + " · " + short(x.hash)
                  : x.name + (x.serial ? " #" + x.serial : ""),
              ) +
              "<small>" +
              esc(opt.text + " · " + kind) +
              "</small></button>",
          )
          .join(""),
    );
    detail.querySelectorAll("[data-hit]").forEach(
      (b) =>
        (b.onclick = async () => {
          const { opt, kind, x } = matches[b.dataset.hit];
          if (eco !== opt.value) {
            $("#economy").value = opt.value;
            await $("#economy").onchange({ target: opt });
            if (!token) return;
          }
          if (kind === "Item") inspect(x.id);
          else if (kind === "Transaction") transaction(x);
          else {
            detail.close();
            navigate("catalog", x.def);
          }
        }),
    );
  } catch {
    if (token)
      show(heading("Search unavailable") + "<p>Refresh and try again.</p>");
  }
};
function drawArt() {
  for (const canvas of document.querySelectorAll("canvas")) {
    if (!canvas.clientWidth) continue;
    canvas.width = 1440;
    canvas.height = 640;
    const c = canvas.getContext("2d");
    c.scale(2, 2);
    let seed = 117;
    function random() {
      seed = (seed * 16807) % 2147483647;
      return seed / 2147483647;
    }
    function poly(points, fill, stroke, width = 1) {
      c.beginPath();
      points.forEach(([x, y], i) => (i ? c.lineTo(x, y) : c.moveTo(x, y)));
      if (fill) {
        c.closePath();
        c.fillStyle = fill;
        c.fill();
      }
      if (stroke) {
        c.strokeStyle = stroke;
        c.lineWidth = width;
        c.stroke();
      }
    }
    for (let i = -16; i < 30; i++) {
      for (const d of [-1, 1])
        poly(
          [
            [0, i * 27],
            [720, i * 27 + d * 360],
          ],
          null,
          "#617fe820",
        );
    }
    for (let i = 0; i < 300; i++) {
      c.fillStyle = random() > 0.5 ? "#8edaff77" : "#9876fa77";
      c.fillRect(random() * 720, random() * 320, random() * 2, 1.6);
    }
    function cube(x, y, s, hue, alpha) {
      c.save();
      c.globalAlpha = alpha;
      c.translate(x, y);
      c.scale(s, s);
      const tone = (l, a = 1) => "hsla(" + hue + ",100%," + l + "%," + a + ")";
      const g = c.createRadialGradient(0, 0, 2, 0, 0, 158);
      g.addColorStop(0, tone(62, 0.7));
      g.addColorStop(1, tone(45, 0));
      c.fillStyle = g;
      c.fillRect(-160, -160, 320, 320);
      const A = [0, -94],
        B = [90, -49],
        C = [0, -4],
        D = [-90, -49],
        E = [0, 94],
        F = [90, 49],
        G = [-90, 49];
      for (const [face, l] of [
        [[D, C, E, G], 36],
        [[B, C, E, F], 19],
        [[A, B, C, D], 58],
      ]) {
        const gradient = c.createLinearGradient(-60, -75, 50, 60);
        gradient.addColorStop(0, tone(l + 24));
        gradient.addColorStop(0.52, tone(l));
        gradient.addColorStop(1, tone(l + 5));
        poly(face, gradient, tone(84), 1.3);
        const lerp = (u, v, t) => u.map((n, j) => n + (v[j] - n) * t);
        for (let j = 0; j < 2; j++)
          for (let k = 1; k < 10; k++) {
            let t = k / 10;
            poly(
              [
                lerp(face[j], face[(j + 1) % 4], t),
                lerp(face[(j + 3) % 4], face[(j + 2) % 4], t),
              ],
              null,
              tone(94, 0.24),
              0.6,
            );
          }
      }
      c.shadowColor = tone(74);
      c.shadowBlur = 15;
      for (const dy of [0, 6, 67, 74])
        poly(
          [
            [-90, -49 + dy],
            [0, -4 + dy],
            [90, -49 + dy],
          ],
          null,
          tone(90),
          dy === 67 ? 3 : 1.4,
        );
      poly(
        [
          [0, -76],
          [54, -49],
          [0, -22],
          [-54, -49],
        ],
        tone(30, 0.45),
        tone(91),
        2,
      );
      poly(
        [
          [0, -64],
          [30, -49],
          [0, -34],
          [-30, -49],
        ],
        tone(91),
      );
      c.restore();
    }
    for (let i = 0; i < 18; i++)
      cube(
        110 + random() * 600,
        random() * 320,
        0.035 + random() * 0.1,
        210 + random() * 65,
        0.6,
      );
    for (let j = 0; j < 4; j++)
      poly(
        [
          [5, 290 + j * 6],
          [375, 105 + j * 6],
          [568, 202 + j * 6],
          [720, 126 + j * 6],
        ],
        null,
        j === 1 ? "#98ebff" : "#876aff",
        1.4,
      );
    cube(180, 203, 0.42, 206, 0.9);
    cube(578, 210, 0.65, 201, 0.95);
    cube(376, 149, 1.2, 250, 1);
    cube(546, 56, 0.22, 263, 0.9);
    cube(262, 266, 0.17, 210, 0.9);
  }
}
drawArt();
