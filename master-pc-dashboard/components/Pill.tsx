type PillTone = "online" | "offline" | "pending";

const TONE_CLASSES: Record<PillTone, string> = {
  online: "bg-green-bg text-green border-green-border",
  offline: "bg-red-bg text-red border-red-border",
  pending: "bg-amber-bg text-amber border-amber-border",
};

const DOT_CLASSES: Record<PillTone, string> = {
  online: "bg-green",
  offline: "bg-red",
  pending: "bg-amber",
};

export default function Pill({
  tone,
  label,
}: {
  tone: PillTone;
  label: string;
}) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 text-[11.5px] font-mono px-2 py-0.5 border ${TONE_CLASSES[tone]}`}
    >
      <span className={`w-1.5 h-1.5 rounded-full ${DOT_CLASSES[tone]}`} />
      {label}
    </span>
  );
}
