import { test, expect } from '@playwright/test';
import { gotoSettled, expectNotNotFound, captureErrors } from './helpers';

// Workbench / resources view (`/zombies`) — the per-account zombie workbench:
// the resource list, service/account filters, and the row → detail deep-link.

test.describe('workbench', () => {
  test('resources view loads without error', async ({ page }) => {
    const errors = await captureErrors(page, async () => {
      await gotoSettled(page, '/zombies');
    });
    await expectNotNotFound(page);
    expect(errors, `workbench raised pageerror(s): ${errors.join(' | ')}`).toEqual([]);
  });

  // Filtering by service narrows the list (and the "ZOMBIE RESOURCES · N"
  // header); the account selector scopes it to one connected account.
  test('filters the resource list by service and by account', async ({ page }) => {
    await gotoSettled(page, '/zombies');
    const header = page.getByText(/^zombie resources · \d+$/i);
    const total = async () => Number((await header.innerText()).match(/(\d+)$/)![1]);
    const all = await total();
    expect(all, 'seed should provide several zombies').toBeGreaterThan(5);

    // Service pill (RDS has 5 seeded zombies).
    await page.getByRole('button', { name: /^Filter resources by RDS/ }).first().click();
    await expect.poll(total).toBeLessThan(all);
    await expect(page.getByRole('checkbox', { name: 'Select db-prod-legacy-reporting', exact: true })).toBeVisible();
    await expect(page.getByRole('checkbox', { name: /^Select i-0abc123prod0001$/ })).toHaveCount(0); // an EC2 row is gone

    // Clear the service filter, then scope to a single account.
    await page.getByRole('button', { name: /^Remove .*filter$/ }).first().click();
    await expect.poll(total).toBe(all);
    await page.getByText('All Accounts').first().click();
    await page.getByText('Seed Dev AWS').first().click();
    await expect.poll(total).toBeLessThan(all);
  });

  // Clicking a zombie row navigates to /detail/:id (GET /resources lookup).
  // This is exactly the journey the original crawl caught 404'ing on Kinesis.
  test('opens a zombie detail from a workbench row', async ({ page }) => {
    await gotoSettled(page, '/zombies');
    await page.getByRole('link', { name: /db-prod-legacy-reporting/ }).first().click();
    await expect(page).toHaveURL(/\/detail\/db-prod-legacy-reporting/);
    await expectNotNotFound(page);
    await expect(page.getByText('db-prod-legacy-reporting').first()).toBeVisible();
  });
});
