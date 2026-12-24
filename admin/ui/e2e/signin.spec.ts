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
  await page.evaluate(() => sessionStorage.setItem("gorf-admin-token", "stale.token.here"));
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

test("the theme is remembered", async ({ page }) => {
  await signIn(page);
  await page.getByRole("group", { name: "Colours" }).getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
});
