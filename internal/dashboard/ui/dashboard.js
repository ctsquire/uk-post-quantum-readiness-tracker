(() => {
  const root = document.documentElement;
  const theme = document.querySelector("#q-theme");
  const dark = matchMedia("(prefers-color-scheme: dark)");
  function setTheme(value) {
    root.dataset.theme = value;
    const next = value === "dark" ? "light" : "dark";
    theme.setAttribute("aria-label", "Switch to " + next + " mode");
    theme.querySelector("use").setAttribute("href", value === "dark" ? "#q-sun" : "#q-moon");
  }
  let preference;
  try { preference = localStorage.getItem("pq-theme"); } catch { /* Private browsing. */ }
  function followSystem() {
    setTheme(preference || (dark.matches ? "dark" : "light"));
  }
  followSystem();
  dark.addEventListener("change", followSystem);
  theme.addEventListener("click", () => {
    preference = root.dataset.theme === "dark" ? "light" : "dark";
    setTheme(preference);
    try { localStorage.setItem("pq-theme", preference); } catch { /* Session only. */ }
  });

  const side = document.querySelector("#q-side");
  const burger = document.querySelector("#q-burger");
  const close = document.querySelector("#q-close");
  const mobile = matchMedia("(max-width: 980px)");
  const main = document.querySelector("main");
  function toggle(open) {
    side.classList.toggle("open", open);
    burger.setAttribute("aria-expanded", String(open));
    document.body.classList.toggle("q-menu-open", open);
    main.inert = open;
    burger.closest("header").inert = open;
    if (open) close.focus();
    else if (mobile.matches) burger.focus();
  }
  burger.setAttribute("aria-controls", "q-side");
  burger.setAttribute("aria-expanded", "false");
  if (mobile.matches && location.hash === "#q-side") toggle(true);
  if (side.querySelector('[data-page="index"][aria-current]')) {
    function markSection() {
      const page = location.hash === "#sectors" ? "sector" :
        ["#directory", "#companies", "#affiliations", "#measurements"].includes(location.hash) ? "org" : "index";
      for (const link of side.querySelectorAll("[data-page]")) {
        if (link.dataset.page === page) link.setAttribute("aria-current", page === "index" ? "page" : "location");
        else link.removeAttribute("aria-current");
      }
    }
    markSection();
    window.addEventListener("hashchange", markSection);
  }
  burger.addEventListener("click", event => {
    event.preventDefault();
    toggle(true);
  });
  side.addEventListener("click", event => {
    if (event.target.closest("#q-close")) event.preventDefault();
    if (side.classList.contains("open") && event.target.closest("a")) toggle(false);
  });
  document.querySelector(".q-skip").addEventListener("click", event => {
    event.preventDefault();
    main.tabIndex = -1;
    main.focus();
  });
  mobile.addEventListener("change", () => toggle(false));
  const downloads = document.querySelector(".q-export");
  document.addEventListener("click", event => {
    if (side.classList.contains("open") && !side.contains(event.target) && !burger.contains(event.target)) toggle(false);
    if (downloads && !event.target.closest(".q-export summary")) downloads.open = false;
  });
  document.addEventListener("keydown", event => {
    if (event.key === "Escape" && downloads?.open) {
      downloads.open = false;
      downloads.querySelector("summary").focus();
    }
    if (!side.classList.contains("open")) return;
    if (event.key === "Escape") toggle(false);
    if (event.key === "Tab") {
      const links = side.querySelectorAll("a");
      const first = links[0], last = links[links.length - 1];
      if (document.activeElement === (event.shiftKey ? first : last)) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
      }
    }
  });
  const stamp = document.querySelector(".q-stamp");
  const finished = document.querySelector("#scan-finished");
  if (stamp && finished) {
    const update = () => {
      const age = Date.now() - Date.parse(finished.dateTime);
      stamp.classList.toggle("recent", age >= 0 && age < 48 * 3600000);
    };
    update();
    setInterval(update, 60000);
  }
})();

// Keep local files, mirrors and other GitHub Pages projects offline.
(() => {
  if (location.origin !== "https://ctsquire.github.io" ||
      !location.pathname.startsWith("/uk-post-quantum-readiness-tracker/") ||
      navigator.globalPrivacyControl === true || navigator.doNotTrack === "1") return;
  const beacon = document.createElement("script");
  beacon.type = "module";
  beacon.src = "https://static.cloudflareinsights.com/beacon.min.js";
  beacon.referrerPolicy = "origin";
  beacon.dataset.cfBeacon = JSON.stringify({
    token: "c7f83745365b4ae19705b6d13b6e21b6",
    spa: false
  });
  document.head.append(beacon);
})();
