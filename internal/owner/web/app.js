"use strict";
const staging = document.documentElement.hasAttribute("data-staging");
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
const sessionKey = "rochain.owner.session";
function rememberSession() {
  if (!token || staging) return;
  try {
    sessionStorage.setItem(
      sessionKey,
      JSON.stringify({ token, deadline, eco, page }),
    );
  } catch {}
}
function lock() {
  try {
    sessionStorage.removeItem(sessionKey);
  } catch {}
  token = "";
  listing = [];
  wallet = "";
  listRun++;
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
  $("#streams").replaceChildren();
  $("#health").textContent = "";
  $("aside").classList.remove("open");
  $("#shell").hidden = true;
  $("#gate").hidden = false;
  $("#toast").hidden = true;
  $("#find").value = "";
  $("#pulse").replaceChildren();
  for (const k of ["history", "streams"]) $("#" + k).replaceChildren();
}
async function api(path, body = {}) {
  const auth = token;
  const r = await fetch(base + path, {
    method: "POST",
    cache: "no-store",
    credentials: staging ? "same-origin" : "omit",
    redirect: "error",
    headers: {
      "Content-Type": "application/json",
      ...(staging ? {} : { Authorization: "Bearer " + token }),
    },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(12000),
  });
  if (auth !== token) throw Error("Session changed");
  if (r.status === 401) {
    lock();
    throw Error(
      path === "login"
        ? "Link expired or already used. Open RoChain again."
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
async function signIn(code, saved) {
  $("#error").textContent = "Opening your economy…";
  try {
    if (saved) {
      token = saved.token;
      deadline = saved.deadline;
    } else {
      token = (await api("login", { code })).token;
      deadline = Date.now() + 1800000;
    }
    const choices = await api("economies");
    if (!choices.length) throw Error("No economies available.");
    $("#economy").replaceChildren(...choices.map((x) => new Option(x, x)));
    eco = choices.includes(saved?.eco) ? saved.eco : choices[0];
    $("#economy").value = eco;
    await refresh(true);
    navigate(Object.hasOwn(pages, saved?.page) ? saved.page : "overview");
    $("#gate").hidden = true;
    $("#shell").hidden = false;
    $("#error").textContent = "";
  } catch (e) {
    lock();
    $("#error").textContent = e.message;
  }
}
$("#logout").onclick = async () => {
  if (staging) {
    lock();
    location.replace("/cdn-cgi/access/logout");
    return;
  }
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
let listAnchor = "",
  listing = [],
  listRun = 0,
  listTimer,
  wallet = "",
  feedBusy = false,
  paused = false;
function paged() {
  return page === "items" || page === "activity";
}
async function loadList() {
  const run = ++listRun;
  if (!paged() && page !== "holders") {
    table();
    return;
  }
  const current = page,
    selected = eco;
  try {
    const result = await api("browse", {
      economy: eco,
      action: page,
      value: $("#search").value.trim(),
      definition: $("#filter").value,
      ticket: offset ? listAnchor : "",
      revision: String(offset * 12),
    });
    if (run !== listRun || selected !== eco || page !== current) return;
    if (!offset) listAnchor = result[0]?.at || result[0]?.created || "";
    listing = result;
    table();
  } catch {
    if (run === listRun) toast("Unable to load records. Try refreshing.");
  }
}
function navigate(k, query = "") {
  listRun++;
  listing = [];
  wallet = "";
  paused = false;
  page = k;
  rememberSession();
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
  $("#pause").hidden = $("#all").hidden = k !== "overview";
  $("#pause").textContent = "Pause";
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
  if (paged() || page === "holders") loadList();
}
nav.onclick = (e) => {
  const b = e.target.closest("[data-nav]");
  if (b) navigate(b.dataset.nav);
};
$("#all").onclick = () => navigate("activity");
$("#search").oninput = $("#filter").onchange = () => {
  offset = 0;
  clearTimeout(listTimer);
  listRun++;
  listTimer = setTimeout(() => (paged() ? loadList() : table()), 180);
};
$("#prev").onclick = () => {
  offset--;
  paged() ? loadList() : table();
};
$("#next").onclick = () => {
  offset++;
  paged() ? loadList() : table();
};
$("#reload").onclick = () => refresh();
async function refresh(strict = false) {
  const seq = ++cycle;
  try {
    const snapshot = await api("snapshot", { economy: eco, id: active });
    if (seq !== cycle) return;
    if (
      data &&
      !strict &&
      page === "overview" &&
      (active ||
        paused ||
        Date.parse(data.events[0]?.at) > Date.parse(snapshot.events[0]?.at))
    )
      snapshot.events = data.events;
    if (
      !strict &&
      page === "overview" &&
      data &&
      (paused || detail.open || $("#rows").matches(":hover"))
    )
      snapshot.events = data.events;
    data = snapshot;
    $("#health").className = "";
    $("#health").textContent =
      "Live · " + new Date(data.time).toLocaleTimeString();
    $("#define").disabled = !data.catalog.some((x) => x.enabled);
    $("#mint").disabled = !data.catalog.some((x) => x.enabled);
    if (!strict) {
      render();
      if (!detail.open && (page === "holders" || (paged() && !offset)))
        loadList();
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
    $("#error").textContent = "Session expired. Open RoChain again.";
  }
}
document.addEventListener("visibilitychange", checkExpiry);
setInterval(checkExpiry, 1000);
let polling = false;
setInterval(async () => {
  if (
    !polling &&
    token &&
    eco &&
    !document.hidden &&
    !busy &&
    !$("#edit").open &&
    $("#gate").hidden &&
    !paused &&
    !wallet &&
    !detail.open
  ) {
    polling = true;
    try {
      await refresh();
    } finally {
      polling = false;
    }
  }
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
  if (x.action === "asset.transfer" && x.op.startsWith("sim_swap_"))
    return "Trade";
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
  for (let id of [
    "hero",
    "stats",
    "charts",
    "pulse",
    "history",
    "streams",
    "activityTitle",
  ])
    $("#" + id).hidden = !home;
  $(".heading").hidden = home;
  $("#columns").classList.toggle("split", home);
  if (home) {
    const totals = data.totals;
    $("#stats").innerHTML = [
      ["activity", "Transactions", totals.transactions],
      ["items", "Items minted", totals.items],
      ["holders", "Active holders", totals.holders],
      ["catalog", "Item types", new Set(data.catalog.map((x) => x.def)).size],
    ]
      .map(
        ([k, t, n]) =>
          '<button data-page="' +
          k +
          '">' +
          icon(k) +
          "<span>" +
          t +
          "</span><strong>" +
          n.toLocaleString() +
          "</strong></button>",
      )
      .join("");
    const recent = data.events.slice(0, 6);
    $("#charts").innerHTML =
      '<div class="row"><h2>Latest events</h2><div class="grow"></div><small></small></div><div class="rail">' +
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
        .join("") || "<p>Issue an item to start the chain.</p>") +
      "</div>";
    const bins = data.hours,
      peak = Math.max(1, ...bins.map((b) => b.total));
    const points = bins.map((b, i) => [
      i * 30 + 6,
      108 - (b.total * 94) / peak,
    ]);
    const path = points.map((p) => p.join(",")).join(" ");
    $("#history").innerHTML =
      '<div class="row"><h2>Event history</h2><div class="grow"></div><small>Events per hour · 24h</small></div><svg viewBox="0 0 702 120" class="plot"><defs><linearGradient id="area" x2="0" y2="1"><stop stop-color="#2681ff" stop-opacity=".2"/><stop offset="1" stop-color="#2681ff" stop-opacity=".01"/></linearGradient></defs><path d="M6 14H696 M6 61H696 M6 108H696" stroke="#edf0f3"/><polygon fill="url(#area)" points="6,108 ' +
      path +
      ' 696,108"/><polyline fill="none" stroke="#1776ed" stroke-width="2" points="' +
      path +
      '"/>' +
      points
        .map(
          ([x, y], i) =>
            '<circle cx="' +
            x +
            '" cy="' +
            y +
            '" r="5"><title>' +
            date(bins[i].at) +
            " · " +
            bins[i].total +
            " events</title></circle>",
        )
        .join("") +
      '</svg><div class="axis"><small>23h ago</small><small>12h ago</small><small>Now</small></div>';
    $("#pulse").innerHTML =
      "<h2>Network pulse</h2>" +
      [
        ["Events · 24h", bins.reduce((a, b) => a + b.total, 0)],
        ["Items in existence", totals.existing],
        ["Held items", totals.held],
        ["Quarantined", totals.quarantined],
        ["Ledger streams", data.streams.length],
      ]
        .map(
          ([k, v]) =>
            '<div class="reading">' +
            k +
            "<b>" +
            v.toLocaleString() +
            "</b></div>",
        )
        .join("");
    $("#streams").innerHTML =
      "<h2>Ledger streams</h2>" +
      (data.streams
        .map(
          (s) =>
            '<div class="stream">' +
            eventButton({ hash: s.head }, s.name) +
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
      source = listing;
      cells = (x) => [
        badge(x),
        mono("#" + x.serial),
        mono(short(x.id)),
        walletLink(x.holder),
        pill(x.custody),
        date(x.created),
        icon("right"),
      ];
      break;
    case "holders": {
      source = listing;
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
        staging ? "Read only" : x.enabled ? "Edit limit " + icon("right") : "Disabled",
      ];
      break;
    case "overview":
      source = data.events;

      headings = ["Item / hash", "Action", "Account", "Age"];
      cells = (x) => [
        x.name
          ? esc(x.name + " #" + x.serial)
          : mono(x.hash.slice(0, 6) + "…" + x.hash.slice(-4)),
        esc(eventLabel(x)),
        walletLink(x.actor) +
          (x.action === "asset.transfer"
            ? " → " + walletLink(x.destination)
            : ""),
        age(x.at),
      ];
      break;
    case "activity":
      source = listing;
      headings = ["Hash", "Action", "Account", "Status", "Time"];
      cells = (x) => [
        mono(short(x.hash)),
        esc(eventLabel(x)),
        walletLink(x.actor) +
          (x.action === "asset.transfer"
            ? " → " + walletLink(x.destination)
            : ""),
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
  let matches = paged()
    ? source
    : source.filter(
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
  if (!paged())
    offset = Math.min(
      Math.max(offset, 0),
      Math.max(0, Math.ceil(n / size) - 1),
    );
  records = paged()
    ? matches.slice(0, 12)
    : matches.slice(offset * size, (offset + 1) * size);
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
      (page === "overview" && !staging
        ? "Issue your first item to start tracking ownership."
        : "Records appear here as the ledger changes.") +
      "</p></div>";
  $("#count").textContent = n
    ? offset * size + 1 + "–" + (offset * size + records.length) + " of " + n
    : "0 records";
  $("#prev").disabled = !offset;
  $("#next").disabled = (offset + 1) * size >= n;
  if (paged()) {
    $("#next").disabled = n <= 12;
    $("#count").textContent = n
      ? offset * 12 +
        1 +
        "–" +
        (offset * 12 + records.length) +
        (n > 12 ? " · more available" : "")
      : "0 records";
  }
  if (page === "overview") {
    $("#prev").hidden = $("#next").hidden = true;
    $("#count").textContent = paused ? "Feed paused" : "Latest 5 · live";
  } else $("#prev").hidden = $("#next").hidden = false;
}
const detail = $("#detail"),
  edit = $("#edit");
detail.onclose = () => {
  wallet = "";
  active = "";
};
function heading(t) {
  return '<div class="row"><h2>' + esc(t) + "</h2>" + close + "</div>";
}
function show(html) {
  detail.innerHTML = html;
  if (!detail.open) detail.showModal();
  detail.scrollTop = 0;
  detail.classList.toggle("wallet", !!wallet);
}
async function inspect(id) {
  wallet = "";
  active = id;
  detail.dataset.snapshot = "";
  show(heading("Item record") + "<p>Loading trace…</p>");
  try {
    const snap = await api("snapshot", { economy: eco, id });
    if (!data || active !== id || !detail.open) return;
    data = {
      ...data,
      items: snap.items,
      family: snap.family,
      trace: snap.trace,
      edits: snap.edits,
      events: [...snap.events, ...data.events.slice(0, 12)],
    };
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
    line("Current holder", walletLink(x.holder)) +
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
    openWallet(x.holder);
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
        (["mint", "reverse", "quarantine", "annotate", "record"].includes(
          x.action,
        )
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
  if (e.target.closest("[data-wallet]")) return;
  const row = e.target.closest("tr[data-click]");
  if (row) select(row);
};
$("#rows").onkeydown = (e) => {
  if (e.key === "Enter" && e.target.dataset.click) select(e.target);
};
document.addEventListener("click", (e) => {
  const b = e.target.closest("button");
  if (!b) return;
  if (b.dataset.wallet) return openWallet(b.dataset.wallet);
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
  if (staging) return toast("Read-only dashboard");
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
async function transaction(x) {
  active = "";
  wallet = "";
  show(heading("Transaction") + "<p>Loading receipt…</p>");
  const selected = eco;
  let neighbors = [];
  try {
    neighbors = await api("browse", {
      economy: eco,
      action: "event",
      id: x.hash,
    });
    if (x.id || x.subject) {
      const snap = await api("snapshot", {
        economy: eco,
        id: x.id || x.subject,
      });
      neighbors.push(...snap.events);
      if (detail.open && selected === eco) data.items = snap.items;
    }
  } catch {
    if (detail.open) show(heading("Could not load transaction"));
    return;
  }
  if (!detail.open || selected !== eco) return;
  data.events = [
    ...new Map([...data.events, ...neighbors].map((v) => [v.hash, v])).values(),
  ];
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
    line("Account", walletLink(x.actor)) +
    (x.action === "asset.transfer"
      ? line("Recipient", walletLink(x.destination))
      : "") +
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
  if (x.action === "asset.transfer" && x.op.startsWith("sim_swap_"))
    html += line("Swap", mono(x.op.slice(0, -2)));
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
  const card = e.target.closest("[data-page]");
  if (card) navigate(card.dataset.page);
  const b = e.target.closest("[data-event]");
  if (b) {
    const x = data.events.find((x) => x.hash === b.dataset.event);
    if (x) transaction(x);
    else {
      api("browse", { economy: eco, action: "event", id: b.dataset.event })
        .then((events) => {
          const hit = events.find((v) => v.hash === b.dataset.event);
          if (hit) transaction(hit);
        })
        .catch(() => toast("Event unavailable"));
    }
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
    if (page !== "overview") navigate("overview");
    $("#find").focus();
  }
});
$("#finder").onsubmit = async (e) => {
  e.preventDefault();
  const q = $("#find").value.trim().toLowerCase();
  if (!q) return;
  if (/^[1-9]\d{0,18}$/.test(q)) return openWallet(q);
  const choices = Array.from($("#economy").options),
    matches = [];
  active = "";
  show(heading("Searching chains…"));
  try {
    for (const opt of choices) {
      const [items, events, baseData] = await Promise.all([
        api("browse", { economy: opt.value, action: "search", value: q }),
        api("browse", { economy: opt.value, action: "activity", value: q }),
        opt.value === eco ? data : api("snapshot", { economy: opt.value }),
      ]);
      const snap = { items, events, catalog: baseData.catalog };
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
      heading("Top matches · " + matches.length) +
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

function walletLink(id) {
  return id
    ? '<button class="link" data-wallet="' +
        esc(id) +
        '">' +
        esc(id) +
        "</button>"
    : "—";
}
let walletBusy = false;
async function openWallet(id, update = false) {
  if (!update) {
    active = "";
    wallet = id;
    show(
      heading("Wallet · " + id) +
        '<div id="balance">Loading holdings…</div><input type="search" id="walletSearch" placeholder="Filter by item, serial or ID" aria-label="Filter wallet"><div id="bag"></div>',
    );
  }
  const owner = eco;
  try {
    const items = await api("browse", {
      economy: eco,
      action: "wallet",
      actor: id,
    });
    if (wallet !== id || eco !== owner || !detail.open) return;
    const filter = $("#walletSearch");
    function draw() {
      const q = filter.value.toLowerCase().trim();
      const shown = items.filter(
        (x) =>
          !q ||
          [x.name, x.id, x.def, "#" + x.serial].some((k) =>
            k.toLowerCase().includes(q),
          ),
      );
      $("#balance").textContent =
        (q ? shown.length + " of " : "") +
        items.length +
        " owned items · " +
        new Set(items.map((x) => x.def)).size +
        " types · " +
        eco;
      $("#bag").innerHTML =
        shown
          .map(
            (x) =>
              '<button data-item="' +
              esc(x.id) +
              '">' +
              badge(x) +
              (x.custody === "quarantined"
                ? pill(x.custody)
                : x.escrow
                  ? "<small>In escrow</small>"
                  : x.leased
                    ? "<small>Leased</small>"
                    : "") +
              "<b>#" +
              esc(x.serial) +
              "</b><code>" +
              esc(x.id) +
              "</code></button>",
          )
          .join("") || "<p>No owned items found in this economy.</p>";
    }
    filter.oninput = draw;
    draw();
  } catch {
    if (wallet === id && $("#balance"))
      $("#balance").textContent = "Wallet unavailable. Retrying…";
  }
}
setInterval(async () => {
  if (wallet && detail.open && !walletBusy && !document.hidden && !edit.open) {
    walletBusy = true;
    try {
      await openWallet(wallet, true);
    } finally {
      walletBusy = false;
    }
  }
}, 2500);
$("#pause").onclick = () => {
  paused = !paused;
  $("#pause").textContent = paused ? "Resume" : "Pause";
  table();
};
async function updateFeed() {
  if (
    feedBusy ||
    paused ||
    busy ||
    !token ||
    !data ||
    page !== "overview" ||
    detail.open ||
    edit.open ||
    document.hidden ||
    !$("#gate").hidden ||
    $("#rows").matches(":hover") ||
    $("#rows").contains(document.activeElement)
  )
    return;
  const owner = eco;
  feedBusy = true;
  try {
    const events = await api("browse", {
      economy: owner,
      action: "feed",
      id: data.events[0]?.hash || "",
    });
    if (
      !data ||
      !events.length ||
      owner !== eco ||
      page !== "overview" ||
      paused ||
      detail.open ||
      edit.open ||
      $("#rows").matches(":hover") ||
      $("#rows").contains(document.activeElement) ||
      events[0].hash === data.events[0]?.hash
    )
      return;
    data.events = events;
    table();
    if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
      const first = $("#rows tbody tr");
      first?.animate(
        [
          { transform: "translateY(-8px)", backgroundColor: "#c8f6e3" },
          { transform: "translateY(0)", backgroundColor: "#fff" },
        ],
        { duration: 210, easing: "ease-out" },
      );
    }
  } catch {
    if (token) $("#health").textContent = "Reconnecting…";
  } finally {
    feedBusy = false;
  }
}
setInterval(updateFeed, 250);
function age(at) {
  const secs = Math.max(0, Math.floor((Date.now() - Date.parse(at)) / 1000));
  return secs < 60
    ? secs + "s"
    : secs < 3600
      ? Math.floor(secs / 60) + "m"
      : secs < 86400
        ? Math.floor(secs / 3600) + "h"
        : Math.floor(secs / 86400) + "d";
}
function acceptLink() {
  if (!location.hash) return;
  const ticket = location.hash.slice(1);
  window.history.replaceState(null, "", location.pathname);
  if (/^\d{13}\.[0-9a-f]{64}$/i.test(ticket)) signIn(ticket);
}
if (!staging) window.addEventListener("hashchange", acceptLink);
if (staging) {
  $("#login h1").textContent = "RoChain staging";
  $("#login small").textContent = "Cloudflare Access · Refresh to reconnect";
  $("#login").querySelectorAll("p:not(#error)").forEach(p => p.remove());
  $("footer").textContent = "Staging database · Read only";
  signIn(null, {token:"access", deadline: Date.now() + 1800000});
} else if (location.hash) acceptLink();
else {
  try {
    const saved = JSON.parse(sessionStorage.getItem(sessionKey));
    if (saved?.token && saved.deadline > Date.now()) signIn(null, saved);
    else sessionStorage.removeItem(sessionKey);
  } catch {}
}
