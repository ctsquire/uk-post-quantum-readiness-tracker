// Keep quick search local and independent of the full directory's filters.
(() => {
  const input = document.getElementById("quick-search");
  const directory = document.getElementById("directory");
  const lookup = directory?.querySelector("#lookup");
  if (!input || !lookup) return;

  const box = input.closest(".q-search");
  const popup = document.createElement("div");
  const message = document.createElement("div");
  const list = document.createElement("div");
  popup.className = "q-results";
  popup.hidden = true;
  message.setAttribute("role", "status");
  list.id = "quick-results";
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", "Search suggestions");
  popup.append(message, list);
  box.append(popup);
  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-controls", list.id);
  input.setAttribute("aria-expanded", "false");
  input.setAttribute("aria-keyshortcuts", "Control+k Meta+k");
  const shortcut = box.querySelector("kbd");
  if (shortcut && /Mac|iPhone|iPad/.test(navigator.platform)) shortcut.textContent = "⌘ K";

  const normalise = text => text.trim().toLowerCase().replaceAll("’", "'").replace(/\s+/g, " ");
  function indexDirectory() {
    const items = [];
    function add(name, link, kind, host, aliases, hash = "", memberIDs = []) {
      const href = link.getAttribute("href") + hash;
      items.push({name, href, kind, host, memberIDs, title: normalise(name), terms: normalise(aliases + " " + host)});
    }
    for (const row of directory.querySelectorAll("#measurements tbody[data-name]")) {
      add(row.dataset.name, row.querySelector("th a"), "Assessment", row.dataset.host || "", row.dataset.name);
    }
    for (const row of directory.querySelectorAll(".group-card")) {
      const link = row.querySelector("strong a");
      const members = [...row.querySelectorAll("[data-affiliation]")];
      const aliases = members.map(m => m.dataset.name).join(" ");
      const website = row.dataset.host || "";
      const host = website.startsWith("https://") ? new URL(website).hostname : website;
      add(link.textContent, link, "Group", host, aliases, "", members.map(m => normalise(m.dataset.affiliation)));
    }
    for (const row of directory.querySelectorAll("#companies li[data-name]")) {
      const title = row.querySelector("strong");
      // Some website entries show a group first and the legal name below it.
      const name = title.querySelector("a") ? row.querySelector("p").textContent.split(" · ")[0] : title.textContent;
      const host = row.dataset.host || row.querySelector(".visit a").textContent;
      add(name, row.querySelector('a[href^="sector/"]'), "Website visit", host, row.dataset.name, "#" + (row.dataset.entry || "entries"));
    }
    return items;
  }

  let items;
  let current = -1;
  function close() {
    current = -1;
    popup.hidden = true;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  }
  function option(title, href, detail) {
    const a = document.createElement("a");
    a.href = href;
    a.id = "quick-option-" + list.childElementCount;
    a.tabIndex = -1;
    a.setAttribute("role", "option");
    a.setAttribute("aria-selected", "false");
    a.textContent = title;
    if (detail) {
      const meta = document.createElement("small");
      meta.textContent = detail;
      a.append(meta);
    }
    list.append(a);
    return a;
  }
  function show() {
    const query = normalise(input.value);
    close();
    if (!query) return;
    items ??= indexDirectory();
    const matches = items.filter(item => item.title.includes(query) || item.terms.includes(query) || item.memberIDs.includes(query));
    function rank(item) {
      if (item.title === query) return 0;
      if (item.title.startsWith(query)) return 1;
      return item.title.includes(query) ? 2 : 3;
    }
    matches.sort((a, b) => rank(a) - rank(b));
    list.replaceChildren();
    for (const item of matches.slice(0, 5)) {
      option(item.name, item.href, [item.kind, item.host].filter(Boolean).join(" · "));
    }
    const all = option(matches.length ? "See all results" : "Search the full directory", "#lookup");
    all.addEventListener("click", event => {
      event.preventDefault();
      directory.querySelector("#sector").value = "";
      lookup.value = input.value.trim();
      lookup.dispatchEvent(new Event("input", {bubbles: true}));
      close();
      lookup.focus({preventScroll: true});
      directory.scrollIntoView({block: "start"});
    });
    popup.hidden = false;
    popup.scrollTop = 0;
    input.setAttribute("aria-expanded", "true");
    const count = matches.length;
    if (!count) message.textContent = "No quick matches";
    else if (count === 1) message.textContent = "1 match";
    else message.textContent = (count > 5 ? "Top 5 of " : "") + count + " matches";
  }

  input.addEventListener("input", show);
  input.addEventListener("focus", show);
  input.addEventListener("click", () => { if (popup.hidden) show(); });
  input.addEventListener("blur", close);
  // Keep focus on the combobox until the option's native click fires.
  popup.addEventListener("mousedown", event => event.preventDefault());
  input.addEventListener("keydown", event => {
    if (event.isComposing) return;
    if (event.key === "Escape" && !popup.hidden) {
      event.preventDefault();
      close();
    } else if (event.key === "Enter" && !popup.hidden) {
      event.preventDefault();
      list.children[Math.max(current, 0)].click();
      close();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      if (popup.hidden) show();
      if (popup.hidden) return;
      event.preventDefault();
      const count = list.childElementCount;
      if (current >= 0) list.children[current].setAttribute("aria-selected", "false");
      if (event.key === "ArrowDown") current = (current + 1) % count;
      else current = current <= 0 ? count - 1 : current - 1;
      const selected = list.children[current];
      selected.setAttribute("aria-selected", "true");
      input.setAttribute("aria-activedescendant", selected.id);
      selected.scrollIntoView({block: "nearest"});
    }
  });
  document.addEventListener("keydown", event => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k" &&
        !event.altKey && !event.shiftKey && !event.defaultPrevented) {
      event.preventDefault();
      input.focus();
      input.select();
      input.scrollIntoView({block: "nearest"});
    }
  });
})();
