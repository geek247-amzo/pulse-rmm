(() => {
  const key = 'pulsermm.appearance';
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  const normalize = value => ['light','dark'].includes(value) ? value : 'system';
  let preference = 'system';
  try { preference = normalize(localStorage.getItem(key)); } catch {}
  function apply() {
    const theme = preference === 'system' ? (media.matches ? 'dark' : 'light') : preference;
    document.documentElement.dataset.theme = theme;
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.content = theme === 'dark' ? '#090d16' : '#f3f6fb';
    for (const input of document.querySelectorAll('[name="appearance"]')) {
      if (input.type === 'radio') input.checked = input.value === preference;
      else input.value = preference;
    }
    const note = document.getElementById('themeStatus');
    if (note) note.textContent = preference === 'system'
      ? 'Follows your device. Currently using ' + theme + ' mode.'
      : 'Applies immediately in this browser.';
  }
  apply();
  document.addEventListener('DOMContentLoaded', apply);
  media.addEventListener('change', apply);
  window.addEventListener('storage', event => {
    if (event.key !== key && event.key !== null) return;
    preference = normalize(event.newValue);
    apply();
  });
  document.addEventListener('change', event => {
    if (event.target.name !== 'appearance') return;
    preference = normalize(event.target.value);
    apply();
    try { localStorage.setItem(key, preference); } catch {}
  });
})();
