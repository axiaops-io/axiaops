import { test, expect, type Page } from '@playwright/test';
import { gotoSettled, expectNotNotFound } from './helpers';

// Dismiss / snooze lifecycle — the highest-value mutating journey.
//
// Flow (POST /dismissals → GET /dismissals → DELETE /dismissals/{id}):
//   1. From the workbench, select a zombie and Dismiss (or Snooze 7d) it.
//   2. It disappears from the active list and appears in the Hidden view.
//   3. Restore it from the Hidden view; it returns to the active list.
//
// MUTATING + SHARED SEED: this spec changes server state for the one seeded
// org. The suite runs workers:1 / fullyParallel:false (see playwright.config.ts)
// so it can't race other specs, and every test restores what it hid — and a
// finally-block revokes any leftover dismissal even if an assertion fails
// midway — so the seed stays clean for re-runs and for later specs.
//
// Selectors are the accessible names the screen already exposes
// (OverviewScreen.jsx): the per-row checkbox "Select <resource_id>", the
// "Bulk actions" toolbar with Dismiss / Snooze 7d / Restore, the confirm dialog
// and the "Hidden (N)" tab. No data-testids needed.

// Highest-cost seeded zombie — always the first row of the default view.
const RESOURCE_ID = 'db-prod-legacy-reporting';

async function revokeAllDismissals(page: Page): Promise<void> {
  const res = await page.request.get('/api/v1/dismissals');
  if (!res.ok()) return;
  for (const d of (await res.json()) as { id: string }[]) {
    await page.request.delete(`/api/v1/dismissals/${d.id}`);
  }
}

async function hideSelected(page: Page, action: 'Dismiss' | 'Snooze 7d'): Promise<void> {
  await page.getByRole('checkbox', { name: `Select ${RESOURCE_ID}`, exact: true }).check();
  const bar = page.getByRole('toolbar', { name: 'Bulk actions' });
  await bar.getByRole('button', { name: action, exact: true }).click();
  const confirm = action === 'Dismiss' ? 'Dismiss All' : 'Snooze All';
  await page.getByRole('button', { name: confirm, exact: true }).click();
}

// Assumes the Hidden tab is already open ("Hidden (N)" is a toggle — clicking it
// again would close it).
async function restoreFromHidden(page: Page): Promise<void> {
  await page.getByRole('checkbox', { name: `Select ${RESOURCE_ID} for bulk restore` }).check();
  await page.getByRole('toolbar', { name: 'Bulk actions' }).getByRole('button', { name: 'Restore', exact: true }).click();
}

test.describe('dismiss / snooze', () => {
  test.beforeEach(async ({ page }) => {
    await revokeAllDismissals(page); // known-clean start, even after a crashed run
    await gotoSettled(page, '/zombies');
    await expectNotNotFound(page);
  });
  test.afterEach(async ({ page }) => {
    await revokeAllDismissals(page);
  });

  test('dismiss a zombie → it moves to Hidden → restore it back', async ({ page }) => {
    const row = page.getByRole('checkbox', { name: `Select ${RESOURCE_ID}`, exact: true });
    await expect(row).toBeVisible();

    await hideSelected(page, 'Dismiss');
    await expect(row).toHaveCount(0); // gone from the active list

    await page.getByRole('button', { name: /^Hidden \(1\)$/ }).click();
    await expect(page.getByRole('checkbox', { name: `Select ${RESOURCE_ID} for bulk restore` })).toBeVisible();
    await expect(page.getByText('dismissed', { exact: true }).first()).toBeVisible();

    await restoreFromHidden(page);
    await expect(page.getByRole('button', { name: /^Hidden \(/ })).toHaveCount(0); // nothing hidden any more
    await page.getByRole('button', { name: 'Zombies', exact: true }).click();
    await expect(row).toBeVisible(); // back in the active list
  });

  test('snooze a zombie for 7 days → it shows as snoozed in Hidden', async ({ page }) => {
    const row = page.getByRole('checkbox', { name: `Select ${RESOURCE_ID}`, exact: true });

    await hideSelected(page, 'Snooze 7d');
    await expect(row).toHaveCount(0);

    await page.getByRole('button', { name: /^Hidden \(1\)$/ }).click();
    await expect(page.getByRole('checkbox', { name: `Select ${RESOURCE_ID} for bulk restore` })).toBeVisible();
    await expect(page.getByText('snoozed', { exact: true }).first()).toBeVisible();

    await restoreFromHidden(page);
    await page.getByRole('button', { name: 'Zombies', exact: true }).click();
    await expect(row).toBeVisible();
  });
});
