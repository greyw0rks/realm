import type { Metadata } from "next";
import "@fontsource-variable/dm-sans";
import "./realm.css";

export const metadata: Metadata = {
  title: { default: "Realm · Gno.land Developer Workspace", template: "%s · Realm" },
  description: "Build with Realm Kit, verify with Guard, and fund work with Bounties.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="en"><body>{children}</body></html>;
}
