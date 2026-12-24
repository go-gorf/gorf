import { expect, test } from "@playwright/test";
import { login, signIn } from "./admin";

test("a wrong password is refused, on the sign-in page", async ({ page }) => {
  await page.goto("/admin");
  await page.getByLabel("Username or email").fill(login().email);
  await page.getByLabel("Password").fill("not the password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
});

test("signing in opens the site administration, and log out leaves it", async ({ page }) => {
  await signIn(page);
  await expect(page.getByText(login().email)).toBeVisible();
  await expect(page).toHaveTitle("Site administration | Todo admin");
  await page.getByRole("button", { name: "Log out" }).click();
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
});

// The server makes a new signing secret when it starts unless it is given
// one, so a browser can hold a token the server no longer takes. The pages
// once sent it with every request and could not get past the error.
test("a token the server no longer takes leads back to signing in", async ({ page }) => {
  await page.goto("/admin");
  // Once the page has settled, or its first look at the server would
  // find the token and clear it before the reload.
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  await page.evaluate(() => (document.cookie = "gorf_token=stale.token.here; Path=/; SameSite=Strict"));
  await page.reload();
  await expect(page.getByText("Your session has ended. Sign in again.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Try again" })).toHaveCount(0);

  const { email, password } = login();
  await page.getByLabel("Username or email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Site administration" })).toBeVisible();
});

test("the models are always listed beside the page, and filtered by name", async ({ page }) => {
  await signIn(page);
  const models = page.getByRole("complementary", { name: "Models" });
  await expect(models.getByRole("link", { name: "Todo", exact: true })).toBeVisible();
  await models.getByLabel("Filter the models").fill("gro");
  await expect(models.getByRole("link", { name: "Group", exact: true })).toBeVisible();
  await expect(models.getByRole("link", { name: "Todo", exact: true })).toHaveCount(0);
});

// A link of the site's own is followed by the page, which changes the
// address and what it shows. The browser once loaded everything again on
// every click.
test("moving between pages does not load the admin again", async ({ page }) => {
  await signIn(page);
  await page.evaluate(() => ((window as unknown as { stayed: boolean }).stayed = true));
  const models = page.getByRole("complementary", { name: "Models" });

  await models.getByRole("link", { name: "Todo", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Select todo to change" })).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/todo$/);
  await page.locator("a.button", { hasText: "Add todo" }).click();
  await expect(page.getByRole("heading", { name: "Add todo" })).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/todo\/new$/);
  await page.getByRole("navigation", { name: "Where you are" }).getByRole("link", { name: "Home" }).click();
  await expect(page.getByRole("heading", { name: "Site administration" })).toBeVisible();
  await expect(page).toHaveURL(/\/admin$/);

  // Back and forward are the browser's, and still no page is loaded.
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Add todo" })).toBeVisible();
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Select todo to change" })).toBeVisible();
  await page.goForward();
  await expect(page.getByRole("heading", { name: "Add todo" })).toBeVisible();

  expect(await page.evaluate(() => (window as unknown as { stayed?: boolean }).stayed)).toBe(true);
});

test("an address inside the admin opens that page, also when loaded afresh", async ({ page }) => {
  await signIn(page);
  await page.goto("/admin/user/1");
  await expect(page.getByRole("heading", { name: "Change user" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Change user" })).toBeVisible();
  await page.goto("/admin/todo?done=true");
  await expect(page.getByRole("heading", { name: "Select todo to change" })).toBeVisible();
  await expect(page.getByRole("group", { name: "Filter by done" }).getByRole("button", { name: "Yes" })).toHaveAttribute("aria-pressed", "true");
});

test("the theme is remembered", async ({ page }) => {
  await signIn(page);
  await page.getByRole("group", { name: "Colours" }).getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
});
