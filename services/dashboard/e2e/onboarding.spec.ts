import { test, expect } from '@playwright/test';
import { gotoSettled, expectNotNotFound, captureErrors } from './helpers';

// Onboarding flow (`/onboarding` → invite / aws-account steps), gated by
// OnboardingGate (src/components/OnboardingGate.jsx).
//
// COMPLETED-ORG behaviour: the `setup` project completes onboarding right after
// bootstrap, so the org these specs run against has `onboarding_completed_at`
// set and OnboardingGate bounces any /onboarding* visit back to `/`. That
// redirect IS the contract for a completed org, so these tests assert it.
//
// The FRESH-org wizard is exercised in auth.setup.ts: right after bootstrap,
// before onboarding is completed, setup asserts the new owner is steered to
// /onboarding → /onboarding/invite and that the aws-account step renders.

test.describe('onboarding', () => {
  test('completed org is redirected away from /onboarding to the dashboard', async ({ page }) => {
    const errors = await captureErrors(page, async () => {
      await gotoSettled(page, '/onboarding');
    });
    await expect(page).toHaveURL(/localhost(:\d+)?\/$|\/$/);
    await expectNotNotFound(page);
    expect(errors, `onboarding redirect raised pageerror(s): ${errors.join(' | ')}`).toEqual([]);
  });

  test('completed org is redirected away from the aws-account step too', async ({ page }) => {
    await gotoSettled(page, '/onboarding/aws-account');
    await expect(page).toHaveURL(/\/$/);
    await expectNotNotFound(page);
  });

  // "What's next" checklist on the org summary. The setup project finishes
  // onboarding with steps_skipped=['invite','aws-account'] and seeds accounts
  // that have never been scanned, so the checklist is still showing the
  // outstanding next steps. (The wizard's own steps are asserted in
  // auth.setup.ts, while the org is still fresh — a completed org can't be
  // sent back to the wizard, so a second "fresh org" fixture isn't needed.)
  test('"What\'s next" panel lists the outstanding next steps', async ({ page }) => {
    await gotoSettled(page, '/');
    await expectNotNotFound(page);
    await expect(page.getByText("What's next", { exact: false }).first()).toBeVisible();
    await expect(page.getByRole('link', { name: /Connect AWS account/ })).toHaveAttribute('href', '/connect');
    await expect(page.getByRole('link', { name: /Run your first scan/ })).toHaveAttribute('href', '/settings/cloud-accounts');
    await expect(page.getByRole('button', { name: "Dismiss what's next checklist" })).toBeVisible();
  });
});
