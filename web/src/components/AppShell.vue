<template>
  <a class="skip-link" href="#main-content">К содержимому</a>
  <div class="app-shell">
    <header class="app-header">
      <a class="brand" href="/" aria-label="Forteria — главная">
        <img class="brand-logo" src="/logo.svg" alt="" width="28" height="28" />
        <img
          class="brand-wordmark"
          src="/wordmark.svg"
          alt="Forteria"
          width="112"
          height="24"
        />
      </a>
      <span class="environment">Этап 0</span>
    </header>
    <main id="main-content" class="app-main" tabindex="-1">
      <slot />
    </main>
  </div>
</template>
