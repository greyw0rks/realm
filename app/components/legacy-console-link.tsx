"use client";

import { useEffect } from "react";
import { consolePages } from "../data";

export function LegacyConsoleLink() {
  useEffect(() => {
    const { pathname, hash, search } = window.location;
    if (pathname !== "/") return;
    const page = hash.slice(1).split("/", 1)[0];
    if (new URLSearchParams(search).get("workspace") === "live" || page === "settings" ||
      consolePages.some(item => item.id === page)) {
      window.location.replace("/console" + search + hash);
    }
  }, []);

  return null;
}
