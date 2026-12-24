import { expect, test } from "@playwright/test";
import { signIn, unique } from "./admin";

/** signInAs signs in with a login of the test's own. */
async function signInAs(page: import("@playwright/test").Page, email: string, password: string) {
  await page.getByLabel("Username or email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("a user is given a password in the admin and signs in with it", async ({ page }) => {
  await signIn(page);
  const email = `${unique("staff").replace(" ", "")}@example.com`;

  await page.goto("/admin/user/new");
  await page.getByLabel("Email").fill(email);
  await page.locator("label.switch").filter({ has: page.locator("#field-staff") }).click();
  await page.locator("label.switch").filter({ has: page.locator("#field-active") }).click();
  await expect(page.locator("#field-active")).toBeChecked();
  await page.getByLabel("Password").fill("first password");
  await page.getByRole("button", { name: "Save and continue editing" }).click();
  await expect(page.getByRole("status")).toContainText("The user was added.");
  // What was typed is not kept on the page, and nothing shows the old one.
  await expect(page.getByLabel("Password")).toHaveValue("");

  await page.getByRole("button", { name: "Log out" }).click();
  await signInAs(page, email, "first password");
  await expect(page.getByRole("heading", { name: "Site administration" })).toBeVisible();
  await page.getByRole("button", { name: "Log out" }).click();

  // The password is changed by someone who may change users.
  await signIn(page);
  await page.getByRole("complementary", { name: "Models" }).getByRole("link", { name: "User", exact: true }).click();
  await page.getByLabel("Search users").fill(email);
  await page.getByRole("button", { name: "Search" }).click();
  await page.getByRole("cell", { name: email }).click();
  await expect(page.getByRole("heading", { name: "Change user" })).toBeVisible();
  await page.getByLabel("Password").fill("second password");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("The user was changed.");
  await page.getByRole("button", { name: "Log out" }).click();

  await signInAs(page, email, "first password");
  await expect(page.getByRole("alert")).toBeVisible();
  await page.getByLabel("Password").fill("");
  await signInAs(page, email, "second password");
  await expect(page.getByRole("heading", { name: "Site administration" })).toBeVisible();
});

test("a password that is too short is refused, beside the field", async ({ page }) => {
  await signIn(page);
  await page.goto("/admin/user/1");
  await expect(page.getByRole("heading", { name: "Change user" })).toBeVisible();
  await page.getByLabel("Password").fill("short");
  await page.getByRole("button", { name: "Save and continue editing" }).click();
  await expect(page.getByText("must be at least 8 characters", { exact: true })).toBeVisible();
  await expect(page.getByRole("status")).toContainText("its password was not set");
});
