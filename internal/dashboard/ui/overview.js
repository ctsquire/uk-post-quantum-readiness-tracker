(() => {
  const chart = document.getElementById("trend-lines");
  const data = document.getElementById("trend-data");
  const range = document.getElementById("trend-range");
  if (!chart || !data || !range) return;
  const scans = JSON.parse(data.textContent);
  for (const run of scans ?? []) run.no_level = run.unknown - run.not_scanned;
  if (!scans?.length) {
    range.disabled = true;
    return;
  }

  const date = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "UTC" });
  const clock = run => run.run_id.slice(11, 17).replace(/(..)(..)(..)/, "$1:$2:$3");
  function add(parent, tag, name) {
    const el = document.createElement(tag);
    if (name) el.className = name;
    parent.append(el);
    return el;
  }
  function svg(parent, tag, attributes) {
    const el = document.createElementNS("http://www.w3.org/2000/svg", tag);
    for (const [key, value] of Object.entries(attributes)) el.setAttribute(key, value);
    parent.append(el);
    return el;
  }

  chart.replaceChildren();
  const plot = add(chart, "div", "q-plot");
  const axis = add(chart, "div", "q-axis");
  axis.setAttribute("aria-hidden", "true");
  plot.tabIndex = 0;
  plot.setAttribute("role", scans.length > 1 ? "slider" : "img");
  const cursor = document.createElement("div");
  cursor.className = "q-cursor";
  const tip = document.createElement("div");
  tip.className = "q-tip";
  tip.setAttribute("aria-hidden", "true");
  let rows, last, selected;
  const x = i => last ? i * 100 / last : 50;

  function draw() {
    // Keep same-day scans distinct. Coordinates follow scan order, not elapsed time.
    rows = scans.slice(-Number(range.value));
    last = rows.length - 1;
    const high = rows.reduce((max, run) => Math.max(max, run.organisations), 1);
    const unit = Math.max(1, 10 ** Math.floor(Math.log10(high / 4)));
    const step = Math.ceil(high / (4 * unit)) * unit;
    plot.replaceChildren();
    axis.replaceChildren();
    for (let i = 0; i <= 4; i++) {
      const line = add(plot, "div", "q-gridline");
      line.style.bottom = i * 25 + "%";
      add(line, "span").textContent = i * step;
    }
    const series = [["level_2_or_higher", "blue"], ["no_level", "unassigned"]];
    // Keep register growth visible instead of drawing it as missing evidence.
    if (scans.some(run => run.not_scanned)) series.push(["not_scanned", "purple"]);
    for (const [field, color] of series) {
      const ink = "var(--" + color + ")";
      const points = rows.map((run, i) => [x(i), 100 - 25 * run[field] / step]);
      if (last) {
        const layer = svg(plot, "svg", { viewBox: "0 0 100 100", preserveAspectRatio: "none", "aria-hidden": true });
        const id = "trend-" + color;
        const fill = svg(svg(layer, "defs", {}), "linearGradient", { id, x2: 0, y2: 1 });
        svg(fill, "stop", { "stop-color": ink, "stop-opacity": 0.17 });
        svg(fill, "stop", { offset: 1, "stop-color": ink, "stop-opacity": 0.01 });
        const d = "M" + points.join(" L");
        svg(layer, "path", { d: d + " L100 100H0Z", fill: "url(#" + id + ")" });
        svg(layer, "path", { d, stroke: ink, fill: "none", "stroke-width": 2.6, "stroke-linejoin": "round" });
      }
      if (last * 12 <= plot.clientWidth) {
        for (const [left, top] of points) {
          const point = add(plot, "i", "q-pt");
          point.style.setProperty("--c", ink);
          point.style.left = left + "%";
          point.style.top = top + "%";
        }
      }
    }
    const ticks = Math.min(last, 5, Math.max(1, Math.floor(plot.clientWidth / 70)));
    const sameDay = last && rows[0].date === rows[last].date;
    for (let i = 0; i <= ticks; i++) {
      const index = ticks ? Math.round(i * last / ticks) : 0;
      const label = add(axis, "span");
      label.style.left = x(index) + "%";
      label.textContent = sameDay ? clock(rows[index]) : date.format(Date.parse(rows[index].date));
    }

    plot.append(cursor, tip);
    if (last) {
      plot.setAttribute("aria-label", "Readiness by scan");
      plot.setAttribute("aria-valuemin", 1);
      plot.setAttribute("aria-valuemax", rows.length);
    }
    show(document.activeElement === plot ? selected : last);
    if (document.activeElement !== plot) hide();
  }

  function show(index) {
    selected = Math.max(0, Math.min(index, last));
    const run = rows[selected];
    const stamp = run.date + " " + clock(run) + " UTC";
    const counts = [run.level_2_or_higher + " at level 2 or higher", run.no_level + " with no level assigned"];
    if (run.not_scanned) counts.push(run.not_scanned + " not scanned");
    if (last) plot.setAttribute("aria-valuenow", selected + 1);
    plot.setAttribute(last ? "aria-valuetext" : "aria-label", [stamp, ...counts].join(", "));
    cursor.hidden = tip.hidden = false;
    cursor.style.left = x(selected) + "%";
    tip.replaceChildren();
    add(tip, "strong").textContent = stamp;
    for (const count of counts) add(tip, "div").textContent = count;
    tip.style.left = Math.max(0, Math.min(plot.clientWidth - tip.offsetWidth,
      x(selected) * plot.clientWidth / 100 - tip.offsetWidth / 2)) + "px";
  }
  function hide() {
    cursor.hidden = tip.hidden = true;
  }
  function point(event) {
    const bounds = plot.getBoundingClientRect();
    const index = Math.round((event.clientX - bounds.left) * last / bounds.width);
    if (tip.hidden || index !== selected) show(index);
  }
  plot.addEventListener("pointermove", point);
  plot.addEventListener("pointerdown", event => {
    point(event);
    plot.focus({ preventScroll: true });
  });
  plot.addEventListener("pointerleave", () => { if (document.activeElement !== plot) hide(); });
  plot.addEventListener("focus", () => show(selected));
  plot.addEventListener("blur", hide);
  plot.addEventListener("keydown", event => {
    const keys = { ArrowLeft: selected - 1, ArrowDown: selected - 1, ArrowRight: selected + 1,
      ArrowUp: selected + 1, Home: 0, End: last };
    if (Object.hasOwn(keys, event.key)) {
      event.preventDefault();
      show(keys[event.key]);
    }
  });
  document.addEventListener("keydown", event => {
    if (event.key === "Escape") hide();
  });
  range.addEventListener("change", draw);
  range.disabled = false;
  draw();
  if ("ResizeObserver" in window) new ResizeObserver(draw).observe(plot);
})();
