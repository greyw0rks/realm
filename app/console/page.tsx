import type { Metadata } from "next";
import { Console } from "../components/console";

export const metadata: Metadata = {
  title: "Developer Console",
};

export default function ConsolePage() {
  return <Console />;
}
