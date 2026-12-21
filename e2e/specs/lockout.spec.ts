import { test, expect } from '@playwright/test';
import {LoginFixture, workerCredentials} from "../fixtures/auth.fixtures";

// Dedicated user from config.e2e.yaml, no other test logs in with it so
// the failed attempts below can never lock out a user another test needs.
const LOCKOUT_USERNAME = 'lockoutuser';

test('should lock out a user after too many failed logins', async ({ page, request }, testInfo) => {
    // the first three wrong passwords are still answered with a 401,
    // the third one locks the account
    for (let attempt = 0; attempt < 3; attempt++) {
        const response = await request.post('http://tinyauth.127.0.0.1.sslip.io/api/user/login', {
            data: { username: LOCKOUT_USERNAME, password: 'wrong-password' },
        });
        expect(response.status()).toBe(401);
    }

    // from now on the account is locked and login attempts are rate limited
    const lockedResponse = await request.post('http://tinyauth.127.0.0.1.sslip.io/api/user/login', {
        data: { username: LOCKOUT_USERNAME, password: 'wrong-password' },
    });
    expect(lockedResponse.status()).toBe(429);

    // the UI shows the rate limit message instead of a generic failure
    const loginFixture = new LoginFixture(page);
    await page.goto('http://tinyauth.127.0.0.1.sslip.io');
    await loginFixture.run(LOCKOUT_USERNAME, 'wrong-password');
    const toast = page.locator('[data-sonner-toast]').first();
    await expect(toast).toBeVisible();
    await expect(toast).toContainText('You failed to login too many times');

    // the lockout is per user, this worker's user can still log in
    const { username, password } = workerCredentials(testInfo.workerIndex);
    await page.goto('http://tinyauth.127.0.0.1.sslip.io');
    await loginFixture.run(username, password);
    await loginFixture.expectSuccess(username);
});
