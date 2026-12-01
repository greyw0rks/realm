import { internalActionGeneric } from "convex/server";

export const tick = internalActionGeneric({
  args: {},
  handler: async () => {
    const origin = process.env.REALM_PUBLIC_ORIGIN?.trim();
    const token = process.env.REALM_WORKER_TOKEN?.trim();
    if (!origin || !token) return { configured: false };
    const endpoint = new URL("/api/internal/tick", origin);
    if (endpoint.protocol !== "https:") throw new Error("Realm workers require HTTPS");
    const response = await fetch(endpoint, {
      method: "POST",
      redirect: "error",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + token },
      body: "{}",
    });
    if (!response.ok) throw new Error("Realm worker returned HTTP " + response.status);
    return await response.json();
  },
});
