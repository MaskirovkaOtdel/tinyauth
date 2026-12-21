import { test, expect, request as playwrightRequest } from '@playwright/test';
import { LoginFixture } from '../fixtures/auth.fixtures';

// OIDC authorization code flow against the tinyauth instance itself.
//
// Mechanics verified against the backend/frontend code (not generic OIDC
// assumptions):
// - The authorize endpoint lives on the main router at GET /authorize (the
//   discovery document at /.well-known/openid-configuration advertises it as
//   `${issuer}/authorize`). It validates the client and redirect URI, then
//   redirects to the frontend consent page at /oidc/authorize carrying an
//   oidc_ticket.
// - The token endpoint is POST /api/oidc/token and supports
//   client_secret_basic (used here) and client_secret_post. It requires the
//   redirect_uri to match the one from the authorize request.
// - The userinfo endpoint is GET /api/oidc/userinfo with a bearer access
//   token. With the profile scope it returns preferred_username; sub is a
//   generated subject identifier, so it is asserted for presence and for
//   matching the id_token subject instead of equalling the username.
// - The client is not trusted, so the consent screen must be shown. Its
//   approve button is labelled "Authorize" and the card title is
//   "Continue to E2E Test Client?".
// - Nothing listens on the redirect URI host, so the redirect is intercepted
//   and fulfilled by the spec.

const issuer = 'https://tinyauth.127.0.0.1.sslip.io';
const clientId = 'e2e-client';
const clientSecret = 'e2e-secret';
const redirectUri = 'http://oidc-test.127.0.0.1.sslip.io/callback';
const state = 'e2e-state';

test('should complete the OIDC authorization code flow', async ({ page }) => {
    const loginFixture = new LoginFixture(page);

    // Intercept the callback redirect: no server listens on that host.
    await page.route(`${redirectUri}**`, async (route) => {
        await route.fulfill({
            status: 200,
            contentType: 'text/html',
            body: '<html><body>oidc callback</body></html>',
        });
    });

    const authorizeUrl =
        `${issuer}/authorize` +
        `?client_id=${encodeURIComponent(clientId)}` +
        `&redirect_uri=${encodeURIComponent(redirectUri)}` +
        `&response_type=code` +
        `&scope=${encodeURIComponent('openid profile')}` +
        `&state=${encodeURIComponent(state)}`;

    await page.goto(authorizeUrl);

    // Not logged in yet: the authorize page forwards to the login page,
    // keeping the oidc ticket so the flow resumes after login.
    await loginFixture.run('user1', 'password');

    // Consent screen for the untrusted client.
    await expect(
        page.getByText('Continue to E2E Test Client?'),
    ).toBeVisible();
    await page.getByRole('button', { name: 'Authorize' }).click();

    // The frontend replaces the location with the callback URL carrying the
    // authorization code, which the route interception above fulfills.
    await page.waitForURL(`${redirectUri}?**`);
    const callbackUrl = new URL(page.url());
    expect(callbackUrl.searchParams.get('state')).toBe(state);
    const code = callbackUrl.searchParams.get('code');
    expect(code).toBeTruthy();

    const apiContext = await playwrightRequest.newContext({
        ignoreHTTPSErrors: true,
    });

    try {
        // Exchange the code at the token endpoint (client_secret_basic).
        const tokenResponse = await apiContext.post(
            `${issuer}/api/oidc/token`,
            {
                headers: {
                    Authorization:
                        'Basic ' +
                        Buffer.from(`${clientId}:${clientSecret}`).toString(
                            'base64',
                        ),
                },
                form: {
                    grant_type: 'authorization_code',
                    code: code!,
                    redirect_uri: redirectUri,
                },
            },
        );
        expect(tokenResponse.ok()).toBeTruthy();
        const tokens = await tokenResponse.json();
        expect(tokens.access_token).toBeTruthy();
        expect(tokens.id_token).toBeTruthy();
        expect(tokens.token_type).toBe('Bearer');

        // The id token must be issued for this client and the same subject
        // that userinfo reports below.
        const idTokenPayload = JSON.parse(
            Buffer.from(
                tokens.id_token.split('.')[1],
                'base64url',
            ).toString('utf8'),
        );
        expect(idTokenPayload.iss).toBe(issuer);
        expect(idTokenPayload.aud).toBe(clientId);
        expect(idTokenPayload.sub).toBeTruthy();

        // Call userinfo with the access token.
        const userinfoResponse = await apiContext.get(
            `${issuer}/api/oidc/userinfo`,
            {
                headers: {
                    Authorization: `Bearer ${tokens.access_token}`,
                },
            },
        );
        expect(userinfoResponse.ok()).toBeTruthy();
        const userinfo = await userinfoResponse.json();
        expect(userinfo.sub).toBe(idTokenPayload.sub);
        expect(userinfo.preferred_username).toBe('user1');
    } finally {
        await apiContext.dispose();
    }
});
