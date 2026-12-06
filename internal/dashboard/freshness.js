(() => {
  const scan = document.getElementById("scan-finished");
  const notice = document.getElementById("scan-freshness");
  const finished = Date.parse(scan.dateTime);
  const staleAfter = 48 * 60 * 60 * 1000;

  function update() {
    const age = Date.now() - finished;
    let message = "";
    if (!Number.isFinite(age) || age < 0) {
      message = "The age of the latest published scan could not be verified.";
    } else if (age >= staleAfter) {
      message = "The published data is stale. The latest scan completed 48 hours ago or earlier.";
    }
    if (notice.textContent !== message) {
      notice.textContent = message;
    }
    notice.hidden = message === "";
  }

  update();
  window.addEventListener("pageshow", update);
  document.addEventListener("visibilitychange", update);
  window.setInterval(update, 60 * 1000);
})();
