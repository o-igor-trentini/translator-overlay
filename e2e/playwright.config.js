import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: ".",
  fullyParallel: true,
  // WebKit é o motor do WKWebView que o Wails usa no macOS; o tamanho é o da janela.
  use: { browserName: "webkit", viewport: { width: 760, height: 580 } },
});
