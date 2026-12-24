import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, type Page } from "@playwright/test";

const here = path.dirname(fileURLToPath(import.meta.url));

/** login is the superuser e2e/server.mjs made for this run. */
export function login(): { email: string; password: string } {
  return JSON.parse(readFileSync(path.join(here, ".run", "login.json"), "utf8"));
}

/** signIn opens the admin and signs in as the run's superuser. */
export async function signIn(page: Page): Promise<void> {
  const { email, password } = login();
  await page.goto("/admin");
  await page.getByLabel("Username or email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Site administration" })).toBeVisible();
}

/** addTodo adds a todo through the form and comes back to the list. */
export async function addTodo(page: Page, title: string, done = false): Promise<void> {
  await page.goto("/admin#/todo/new");
  await page.getByLabel("Title").fill(title);
  if (done) {
    await page.locator("label.switch").filter({ has: page.locator("#field-done") }).click();
    await expect(page.locator("#field-done")).toBeChecked();
  }
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Select todo to change" })).toBeVisible();
}

/** unique makes a name no other test uses, since they share a database. */
export function unique(word: string): string {
  return `${word} ${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
}
