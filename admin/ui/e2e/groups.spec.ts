import { expect, test } from "@playwright/test";
import { signIn, unique } from "./admin";

test("a group is made with permissions and a user is put in it", async ({ page }) => {
  await signIn(page);
  const group = unique("editors").replace(" ", "-");

  await page.goto("/admin/group/new");
  await page.getByLabel("Name").fill(group);
  await page.getByLabel("change_todo").check();
  await page.getByLabel("view_todo").check();
  await page.getByRole("button", { name: "Save and continue editing" }).click();
  await expect(page).toHaveURL(/\/admin\/group\/\d+$/);
  await expect(page.getByLabel("change_todo")).toBeChecked();
  await expect(page.getByLabel("delete_todo")).not.toBeChecked();

  // The group was made after the pages loaded: a user's form must offer it.
  await page.goto("/admin/user/1");
  await page.getByLabel(group).check();
  await page.getByRole("button", { name: "Save and continue editing" }).click();
  await expect(page.getByRole("status")).toContainText("was changed");
  await page.reload();
  await expect(page.getByLabel(group)).toBeChecked();
});
