import { defineConfig, devices } from "@playwright/test";

const address = process.env.E2E_ADDR ?? "127.0.0.1:8794";

// The tests drive the admin's pages as Go serves them, from admin/dist,
// in the todo example: build the pages first (`just admin`).
export default defineConfig({
  testDir: "e2e",
  // One database is shared, so one test at a time.
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: `http://${address}`,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "node e2e/server.mjs",
    url: `http://${address}/health`,
    reuseExistingServer: false,
    timeout: 180_000,
  },
});
