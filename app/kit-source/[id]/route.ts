import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { packages } from "../../data";

export async function GET(_request: Request, context: { params: Promise<{ id: string }> }) {
  const { id } = await context.params;
  const entry = packages.find(item => item.id === id);
  if (!entry) return new Response("Package not found", { status: 404 });
  const source = await readFile(join(process.cwd(), "contracts/p", entry.id, entry.id + ".gno"), "utf8");
  return new Response(source, { headers: { "Content-Type": "text/plain; charset=utf-8" } });
}
