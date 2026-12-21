import { z } from "zod";

export const totpSchema = z.object({
  code: z.string().min(1),
});

export type TotpSchema = z.infer<typeof totpSchema>;
