import type { StageT } from "@/lib/api";

export const STAGE_META: Record<StageT, { label: string; color: string; weight: number }> = {
  prospecting: { label: "Prospecting", color: "hsl(215 70% 60%)", weight: 0.1 },
  qualification: { label: "Qualification", color: "hsl(262 83% 66%)", weight: 0.25 },
  proposal: { label: "Proposal", color: "hsl(38 92% 55%)", weight: 0.5 },
  negotiation: { label: "Negotiation", color: "hsl(190 80% 50%)", weight: 0.75 },
  won: { label: "Won", color: "hsl(152 60% 45%)", weight: 1 },
  lost: { label: "Lost", color: "hsl(0 72% 60%)", weight: 0 },
};
