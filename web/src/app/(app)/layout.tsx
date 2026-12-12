"use client";

import { useState } from "react";

import { Copilot } from "@/components/copilot";
import { Shell } from "@/components/shell";

export default function AppLayout({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <Shell onOpenCopilot={() => setOpen(true)}>
      {children}
      <Copilot open={open} onClose={() => setOpen(false)} />
    </Shell>
  );
}
