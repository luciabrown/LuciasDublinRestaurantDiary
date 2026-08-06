const { defineConfig } = require("@playwright/test");
const path = require("path");
const { PORT, FIXTURE_DB } = require("./config");

module.exports = defineConfig({
  testDir: "./tests",
  timeout: 30_000,
  fullyParallel: false,
  retries: 0,
  webServer: {
    command: "go run ./cmd/server",
    cwd: path.join(__dirname, ".."),
    url: `http://localhost:${PORT}/healthz`,
    reuseExistingServer: false,
    timeout: 60_000,
    env: {
      DATABASE_URL: `file:${FIXTURE_DB}`,
      TURSO_AUTH_TOKEN: "",
      PORT: String(PORT),
    },
  },
  use: {
    baseURL: `http://localhost:${PORT}`,
  },
});
