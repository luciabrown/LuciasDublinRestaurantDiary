const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");
const { FIXTURE_DB } = require("./config");

// Runs before Playwright starts (see package.json's "pretest" script), so it
// completes before the webServer config brings up the app server against
// this same file — deletes any leftover fixture db and re-seeds it via
// cmd/e2eseed, so every run starts from clean, known content.
for (const suffix of ["", "-shm", "-wal"]) {
  const f = FIXTURE_DB + suffix;
  if (fs.existsSync(f)) fs.unlinkSync(f);
}

execFileSync("go", ["run", "./cmd/e2eseed"], {
  cwd: path.join(__dirname, ".."),
  env: { ...process.env, DATABASE_URL: `file:${FIXTURE_DB}`, TURSO_AUTH_TOKEN: "" },
  stdio: "inherit",
});
