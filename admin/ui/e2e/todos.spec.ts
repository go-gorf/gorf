import { expect, test } from "@playwright/test";
import { addTodo, signIn, unique } from "./admin";

test.beforeEach(async ({ page }) => {
  await signIn(page);
});

test("the three Save buttons go where they say", async ({ page }) => {
  const first = unique("First");
  const second = unique("Second");

  await page.goto("/admin/todo/new");
  await page.getByLabel("Title").fill(first);
  await page.getByRole("button", { name: "Save and add another" }).click();
  await expect(page.getByRole("status")).toContainText("was added");
  await expect(page).toHaveURL(/\/admin\/todo\/new$/);
  await expect(page.getByLabel("Title")).toHaveValue("");

  await page.getByLabel("Title").fill(second);
  await page.getByRole("button", { name: "Save and continue editing" }).click();
  await expect(page).toHaveURL(/\/admin\/todo\/\d+$/);
  await expect(page.getByRole("heading", { name: "Change todo" })).toBeVisible();

  await page.getByLabel("Title").fill(second + ", changed");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Select todo to change" })).toBeVisible();
  await expect(page.getByRole("status")).toContainText("The todo was changed.");
  await expect(page).toHaveTitle("Select todo to change | Todo admin");
  await expect(page.getByRole("cell", { name: first })).toBeVisible();
  await expect(page.getByRole("cell", { name: second + ", changed" })).toBeVisible();
});

test("a field for long text is a text area from the start", async ({ page }) => {
  await page.goto("/admin/todo/new");
  // The model says its notes are long text; its title is one line.
  await expect(page.locator("textarea#field-notes")).toBeVisible();
  await expect(page.locator("input#field-title")).toBeVisible();
});

test("a form says which field is wrong", async ({ page }) => {
  await page.goto("/admin/todo/new");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("is required")).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/todo\/new$/);
});

test("a time set with the picker is kept", async ({ page }) => {
  await page.goto("/admin/todo/new");
  await page.getByLabel("Title").fill(unique("Due"));
  await page.getByRole("button", { name: "Now", exact: true }).click();
  const picked = await page.locator("#field-due").inputValue();
  expect(picked).not.toBe("");
  await page.getByRole("button", { name: "Save and continue editing" }).click();
  await expect(page).toHaveURL(/\/admin\/todo\/\d+$/);
  await expect(page.locator("#field-due")).toHaveValue(picked);
});

test("a list is searched and narrowed by its filters", async ({ page }) => {
  const word = unique("filterable").replace(" ", "");
  await addTodo(page, `${word} open`);
  await addTodo(page, `${word} finished`, true);

  await page.getByLabel("Search todos").fill(word);
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByText("2 todos")).toBeVisible();

  const done = page.getByRole("group", { name: "Filter by done" });
  await done.getByRole("button", { name: "Yes" }).click();
  await expect(page.getByText("1 todo", { exact: true })).toBeVisible();
  await expect(page.getByRole("cell", { name: `${word} finished` })).toBeVisible();
  await expect(page.getByRole("cell", { name: `${word} open` })).toHaveCount(0);
  await expect(page).toHaveURL(/done=true/);

  await done.getByRole("button", { name: "No" }).click();
  await expect(page.getByRole("cell", { name: `${word} open` })).toBeVisible();
  await expect(page.getByRole("cell", { name: `${word} finished` })).toHaveCount(0);

  await page.getByRole("button", { name: "Clear", exact: true }).click();
  await expect(page).not.toHaveURL(/done=|search=/);
});

test("ticked rows are deleted only after a question", async ({ page }) => {
  const word = unique("deletable").replace(" ", "");
  await addTodo(page, `${word} one`);
  await addTodo(page, `${word} two`);
  await page.getByLabel("Search todos").fill(word);
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByText("2 todos")).toBeVisible();

  await expect(page.getByRole("button", { name: "Delete selected" })).toHaveCount(0);
  await page.getByLabel("Select all on this page").check();
  await expect(page.getByText("2 of 2 selected")).toBeVisible();

  await page.getByRole("button", { name: "Delete selected" }).click();
  const question = page.getByRole("alertdialog");
  await expect(question).toContainText("Are you sure?");
  await question.getByRole("button", { name: "No, take me back" }).click();
  await expect(page.getByRole("cell", { name: `${word} one` })).toBeVisible();

  await page.getByRole("button", { name: "Delete selected" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Yes, I'm sure" }).click();
  await expect(page.getByText("No todos match.")).toBeVisible();
});
