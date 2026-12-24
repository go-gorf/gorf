import { expect, test } from "@playwright/test";
import { login, unique } from "./admin";

// The browsable API: the todo example's routes, opened in a browser.

test("the root lists the routes, and a route shows what it answers", async ({ page }) => {
  await page.goto("/browse");
  await expect(page.getByRole("heading", { name: "Todo API" })).toBeVisible();
  await page.getByRole("link", { name: "/api/todos", exact: true }).click();

  await expect(page.getByText("HTTP 200 OK")).toBeVisible();
  await expect(page.getByText("Allow: GET, POST")).toBeVisible();
  await expect(page.getByLabel("The reply")).toContainText('"results"');
  // The way back, and the same address as plain JSON.
  await expect(page.getByRole("navigation", { name: "Where you are" }).getByRole("link", { name: "API root" })).toBeVisible();
  await expect(page.getByRole("link", { name: "as JSON" })).toHaveAttribute("href", "/api/todos?format=json");
});

test("a client that does not ask for a page still gets JSON", async ({ request }) => {
  const reply = await request.get("/api/todos", { headers: { Accept: "application/json" } });
  expect(reply.headers()["content-type"]).toContain("application/json");
  expect(await reply.json()).toHaveProperty("results");
});

test("what needs a sign-in says so, and works once signed in", async ({ page }) => {
  const title = unique("Browsed");
  await page.goto("/api/todos");
  await expect(page.getByText("HTTP 200 OK")).toBeVisible();

  // Anyone may read; only someone signed in may add.
  await page.locator("#POST-title").fill(title);
  await page.getByRole("button", { name: "POST", exact: true }).click();
  await expect(page.getByText("HTTP 401 Unauthorized")).toBeVisible();
  await page.getByRole("link", { name: "Sign in", exact: true }).click();

  const { email, password } = login();
  await page.getByLabel("Username or email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("main").getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
  await expect(page.getByText("HTTP 200 OK")).toBeVisible();

  // A field that is wrong is said beside it.
  await page.getByRole("button", { name: "POST", exact: true }).click();
  await expect(page.getByText("HTTP 400 Bad Request")).toBeVisible();
  await expect(page.getByText("is required", { exact: true })).toBeVisible();

  await page.locator("#POST-title").fill(title);
  await page.locator("#POST-priority").fill("3");
  await page.getByRole("button", { name: "POST", exact: true }).click();
  await expect(page.getByText("HTTP 201 Created")).toBeVisible();
  // The owner is the serializer's doing: never sent, and whoever signed in.
  await expect(page.getByLabel("The reply")).toContainText(/"owner": "\d+"/);

  // The new object's own page, and its other methods.
  await page.getByText("Created:").getByRole("link").click();
  await expect(page.getByText("Allow: GET, PUT, PATCH, DELETE")).toBeVisible();
  await expect(page.getByLabel("The reply")).toContainText(title);
  await page.getByRole("tab", { name: "PATCH" }).click();
  await page.locator("#PATCH-done").check();
  await page.getByRole("button", { name: "PATCH", exact: true }).click();
  await expect(page.getByText("HTTP 200 OK")).toBeVisible();
  await expect(page.getByLabel("The reply")).toContainText('"done": true');
  // Only what was changed was sent.
  await page.getByText("What was sent").click();
  await expect(page.locator("details pre")).toHaveText(/^\{\s*"done": true\s*\}$/);

  // The list is searched and filtered from its query parameters.
  await page.getByRole("navigation", { name: "Where you are" }).getByRole("link", { name: "todos" }).click();
  await page.locator("#query-search").fill(title);
  await page.locator("#query-done").selectOption("true");
  await page.getByRole("button", { name: "GET", exact: true }).click();
  await expect(page).toHaveURL(/done=true/);
  await expect(page.getByText("1 in all")).toBeVisible();
  await page.getByLabel("The reply").getByRole("link").first().click();

  page.on("dialog", (dialog) => void dialog.accept());
  await page.getByRole("tab", { name: "DELETE" }).click();
  await page.getByRole("button", { name: "DELETE", exact: true }).click();
  await expect(page.getByText("HTTP 204 No Content")).toBeVisible();
  await expect(page.getByText("Deleted.")).toBeVisible();
});

test("signing in to the admin signs in to the browsable API, and to a plain link", async ({ page }) => {
  const { email, password } = login();
  await page.goto("/admin");
  await page.getByLabel("Username or email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("button", { name: "Log out" })).toBeVisible();

  // The browsable API knows who that is, without asking again.
  await page.goto("/api/todos");
  await expect(page.getByText("HTTP 200 OK")).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();

  // So does a plain request, which the page's own token never reached:
  // the admin's API is for staff only.
  expect((await page.request.get("/admin/api")).status()).toBe(200);

  // Signing out here signs out of the admin too.
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  expect((await page.request.get("/admin/api")).status()).toBe(401);
  await page.goto("/admin");
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
});

test("the pages have a switch for light and dark, and a footer", async ({ page }) => {
  await page.goto("/api/todos");
  await page.getByRole("group", { name: "Colours" }).getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.getByRole("group", { name: "Colours" }).getByRole("button", { name: "Auto" }).click();
  await expect(page.locator("html")).not.toHaveAttribute("data-theme", /.+/);
  await expect(page.getByRole("contentinfo")).toContainText("Powered by gorf");
});
