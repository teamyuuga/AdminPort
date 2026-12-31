(() => {
  const key = "adminport.theme";
  const root = document.documentElement;
  function apply(value) {
    if (value === "dark" || value === "light") root.dataset.theme = value;
    else delete root.dataset.theme;
  }
  try { apply(localStorage.getItem(key)); } catch { apply(null); }
  document.addEventListener("DOMContentLoaded", () => {
    const mode = document.querySelector(".mode");
    const select = mode.querySelector("select");
    select.value = root.dataset.theme || "system";
    mode.hidden = false;
    select.addEventListener("change", () => {
      apply(select.value);
      try {
        if (root.dataset.theme) localStorage.setItem(key, select.value);
        else localStorage.removeItem(key);
      } catch { /* Private storage can be unavailable. */ }
    });
    window.addEventListener("storage", (event) => {
      if (event.key !== key && event.key !== null) return;
      apply(event.newValue);
      select.value = root.dataset.theme || "system";
    });
  });
})();
