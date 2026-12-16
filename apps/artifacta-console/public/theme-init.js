// Runs synchronously in <head> before first paint so the saved theme applies
// without a flash. Kept outside the bundle (classic script, no imports) and
// served from /_static/ so the page CSP needs no 'unsafe-inline'.
(function () {
  try {
    var t = localStorage.getItem("artifacta.theme");
    if (t === "light" || t === "dark")
      document.documentElement.setAttribute("data-theme", t);
  } catch (e) {
    /* storage blocked: follow the system theme */
  }
})();
