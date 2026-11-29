(function () {
  try {
    var saved = localStorage.getItem('wghub-theme')
    var dark =
      saved === 'dark' ||
      ((saved === 'system' || !saved) &&
        window.matchMedia('(prefers-color-scheme: dark)').matches)
    if (dark) document.documentElement.classList.add('dark')
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
  } catch (e) {
    /* ignore */
  }
})()
