type StatTone = "default" | "online" | "amber";

const TONE_CLASSES: Record<StatTone, string> = {
  default: "text-ink",
  online: "text-green",
  amber: "text-amber",
};

export default function StatCard({
  value,
  label,
  tone = "default",
}: {
  value: string | number;
  label: string;
  tone?: StatTone;
}) {
  return (
    <div className="bg-panel border border-line px-4 py-3.5">
      <div className={`font-mono text-[26px] font-semibold leading-none ${TONE_CLASSES[tone]}`}>
        {value}
      </div>
      <div className="text-xs text-ink-soft mt-1.5">{label}</div>
    </div>
  );
}
