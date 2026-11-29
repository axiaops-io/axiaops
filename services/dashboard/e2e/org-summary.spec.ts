import { test, expect } from '@playwright/test';
import { gotoSettled, expectNotNotFound, captureErrors } from './helpers';

// Org summary (`/`) — the landing screen. With seeded data it renders savings
// tiles and a per-account / per-service breakdown.

test.describe('org summary', () => {
  test('renders without error and is not the NotFound page', async ({ page }) => {
    const errors = await captureErrors(page, async () => {
      await gotoSettled(page, '/');
    });
    await expectNotNotFound(page);
    expect(errors, `org summary raised pageerror(s): ${errors.join(' | ')}`).toEqual([]);
    // The summary always renders the org name / app chrome — body has content.
    await expect(page.locator('body')).not.toBeEmpty();
  });

  // The seed populates potential-savings figures and a per-account rollup
  // (GET /summary + /summary/by-account). Assert the structure and that the
  // figures are real non-zero numbers — not the exact seed values, so a seed
  // tweak doesn't break the suite.
  test('shows savings tiles and the per-account waste rollup from seeded data', async ({ page }) => {
    await gotoSettled(page, '/');
    for (const label of [/monthly waste/i, /total zombies/i, /waste ratio/i, /total spend/i]) {
      await expect(page.getByText(label).first()).toBeVisible();
    }
    const waste = page.getByText(/^USD \d+\.\d{2}$/).first();
    await expect(waste).toBeVisible();
    expect(parseFloat((await waste.innerText()).replace('USD', '')), 'seeded waste should be > 0').toBeGreaterThan(0);

    // Per-service breakdown is populated from the seed.
    await expect(page.getByText(/waste by service/i)).toBeVisible();
    await expect(page.getByText(/^\d+ resources?$/).first()).toBeVisible();

    // Per-account rollup: every seeded account is a row with its own waste
    // figure and zombie count (GET /summary/by-account).
    for (const label of ['Seed Production AWS', 'Seed Staging AWS', 'Seed Dev AWS']) {
      const row = page.getByRole('link', { name: new RegExp(label) });
      await expect(row).toBeVisible();
      await expect(row).toContainText(/USD \d+\.\d{2}/);
      await expect(row).toContainText(/\d+ zombies?/);
    }
  });
});
