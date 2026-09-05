import Panel from "@/components/Panel";
import { SoftwarePackage } from "@/lib/types";

export default function SoftwareView({
  software,
  onPush,
  onActivate,
}: {
  software: SoftwarePackage[];
  onPush: (index: number) => void;
  onActivate: (index: number) => void;
}) {
  return (
    <Panel title="Available packages">
      <div>
        {software.map((s, i) => {
          const stateLabel =
            s.state === "available"
              ? "not pushed"
              : s.state === "pushing"
                ? `pushing — ${s.progress}%`
                : "installed · 24/24";

          return (
            <div
              key={s.name}
              className="py-3.5 border-b border-line last:border-b-0 flex items-center gap-4"
            >
              <div className="flex-1">
                <div className="font-semibold text-sm">{s.name}</div>
                <div className="text-[12.5px] text-ink-soft mt-0.5">
                  {s.desc}
                </div>
              </div>
              <div className="progress-track">
                <div
                  className="progress-bar"
                  style={{ width: `${s.progress}%` }}
                />
              </div>
              <div className="font-mono text-[11px] text-ink-soft w-[150px] flex-shrink-0">
                {stateLabel}
              </div>
              {s.state === "available" && (
                <button
                  onClick={() => onPush(i)}
                  className="bg-accent border border-accent text-white px-[13px] py-[7px] text-[12.5px] font-medium hover:bg-accent-dark"
                >
                  Push to all PCs
                </button>
              )}
              {s.state === "pushing" && (
                <button
                  disabled
                  className="border border-ink bg-panel text-ink px-[13px] py-[7px] text-[12.5px] font-medium opacity-45 cursor-not-allowed"
                >
                  Pushing…
                </button>
              )}
              {s.state === "installed" && s.tile && (
                <button
                  onClick={() => onActivate(i)}
                  className="bg-accent border border-accent text-white px-[13px] py-[7px] text-[12.5px] font-medium hover:bg-accent-dark"
                >
                  Activate as tile
                </button>
              )}
              {s.state === "installed" && !s.tile && (
                <button
                  disabled
                  className="border border-ink bg-panel text-ink px-[13px] py-[7px] text-[12.5px] font-medium opacity-45 cursor-not-allowed"
                >
                  No tile
                </button>
              )}
            </div>
          );
        })}
      </div>
    </Panel>
  );
}
