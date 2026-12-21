import { z } from "zod";

// The app and user contexts already zod-parse their responses and throw
// on a contract mismatch. The mutation responses below were the
// exception: they were read straight off the axios response, so a
// drifted or error-shaped body turned into location.replace(undefined)
// or a silently wrong branch instead of a diagnosable failure. Parse
// them the same way and let the mutation error handlers deal with it.
export const loginResponseSchema = z.object({
  totpPending: z.boolean().optional(),
});

export type LoginResponse = z.infer<typeof loginResponseSchema>;

export const oauthUrlResponseSchema = z.object({
  url: z.string().url(),
});

export type OAuthUrlResponse = z.infer<typeof oauthUrlResponseSchema>;

export const authorizeCompleteResponseSchema = z.object({
  redirect_uri: z.string().url(),
});

export type AuthorizeCompleteResponse = z.infer<
  typeof authorizeCompleteResponseSchema
>;
