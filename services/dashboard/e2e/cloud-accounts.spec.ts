import { test, expect } from '@playwright/test';
import { gotoSettled, expectNotNotFound, captureErrors } from './helpers';

// Cloud accounts — the connected-account list (`/settings/cloud-accounts`) and
// the per-account settings page (`/settings/cloud-accounts/:id`).

test.describe('cloud accounts', () => {
  test('accounts list loads without error', async ({ page }) => {
    const errors = await captureErrors(page, async () => {
      await gotoSettled(page, '/settings/cloud-accounts');
    });
    await expectNotNotFound(page);
    expect(errors, `cloud accounts list raised pageerror(s): ${errors.join(' | ')}`).toEqual([]);
  });

  test('legacy /cloud-accounts redirects into /settings/cloud-accounts', async ({ page }) => {
    await gotoSettled(page, '/cloud-accounts');
    await expect(page).toHaveURL(/\/settings\/cloud-accounts$/);
    await expectNotNotFound(page);
  });

  // Opening an account row → /settings/cloud-accounts/:id (account settings:
  // label, region, scan interval). GET /accounts populates the list.
  test('opens account settings from a seeded account row', async ({ page }) => {
    await gotoSettled(page, '/settings/cloud-accounts');
    await page.getByRole('link', { name: 'Manage Seed Production AWS' }).first().click();
    await expect(page).toHaveURL(/\/settings\/cloud-accounts\/[^/]+$/);
    await expectNotNotFound(page);
    await expect(page.getByRole('heading', { name: 'Seed Production AWS' })).toBeVisible();
    await expect(page.getByText('Account Details')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save Changes' })).toBeVisible();
  });
});
