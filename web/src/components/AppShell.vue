<template>
  <a class="skip-link" href="#main-content">К содержимому</a>
  <div class="app-shell">
    <header class="app-header">
      <a class="brand" href="/" aria-label="Forteria — главная">
        <img
          class="brand-lockup"
          src="/brand/forteria-horizontal.svg"
          alt="Forteria"
          width="126"
          height="28"
        />
      </a>
      <span class="environment">Этап 1</span>
    </header>
    <main id="main-content" class="app-main" tabindex="-1">
      <slot />
    </main>
  </div>
</template>
