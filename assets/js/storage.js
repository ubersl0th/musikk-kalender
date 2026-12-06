// Tiny localStorage helper used from Datastar expressions (data-persist is a
// Datastar Pro feature). Every access is guarded: private mode or blocked
// storage simply means opened doors are not remembered.
(() => {
  const KEY = "musikk-kalender:opened";
  window.mk = {
    load() {
      try {
        const v = JSON.parse(localStorage.getItem(KEY) || "[]");
        return Array.isArray(v) ? v.filter((d) => Number.isInteger(d) && d >= 1 && d <= 24) : [];
      } catch {
        return [];
      }
    },
    // save stores the de-duplicated, sorted list and returns it, so it can be
    // used inline: $opened = mk.save([...$opened, $day])
    save(days) {
      const clean = [...new Set(days)].sort((a, b) => a - b);
      try {
        localStorage.setItem(KEY, JSON.stringify(clean));
      } catch {}
      return clean;
    },
  };
})();
