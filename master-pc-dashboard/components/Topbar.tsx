"use client";

import { useEffect, useState } from "react";
import { ViewMeta } from "@/lib/types";

function formatClock(now: Date): string {
  const date = now.toLocaleDateString(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
  });
  const time = now.toLocaleTimeString();
  return `${date} · ${time}`;
}

export default function Topbar({ meta }: { meta: ViewMeta }) {
  // Empty on first render so server and client markup match; filled in on mount.
  const [clock, setClock] = useState("");

  useEffect(() => {
    setClock(formatClock(new Date()));
    const id = setInterval(() => setClock(formatClock(new Date())), 1000);
    return () => clearInterval(id);
  }, []);

  return (
    <div className="flex justify-between items-end mb-[22px]">
      <div>
        <h2 className="m-0 text-[21px] font-semibold">{meta.title}</h2>
        <div className="text-ink-soft text-[13px] mt-[3px]">{meta.desc}</div>
      </div>
      <div className="font-mono text-xs text-ink-faint text-right">
        {clock}
      </div>
    </div>
  );
}
