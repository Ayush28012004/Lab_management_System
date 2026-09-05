import Panel from "@/components/Panel";
import { Tile } from "@/lib/types";

export default function TilesView({
  tiles,
  onToggle,
}: {
  tiles: Tile[];
  onToggle: (index: number) => void;
}) {
  return (
    <Panel title="Activated tools shown to students, lab-wide">
      <div>
        {tiles.map((t, i) => (
          <div
            key={t.name}
            className="flex items-center gap-4 py-3.5 border-b border-line last:border-b-0"
          >
            <div className="w-[38px] h-[38px] border-[1.5px] border-ink flex items-center justify-center font-mono font-semibold text-sm flex-shrink-0">
              {t.letter}
            </div>
            <div className="flex-1">
              <div className="font-semibold text-sm">{t.name}</div>
              <div className="text-[12.5px] text-ink-soft mt-0.5">
                {t.desc}
              </div>
              <div className="text-[11px] text-ink-faint font-mono mt-1">
                installed on {t.installed}/24 PCs
              </div>
            </div>
            <div
              onClick={() => onToggle(i)}
              className={`toggle-track ${t.active ? "is-on" : ""}`}
            >
              <div className="toggle-knob" />
            </div>
          </div>
        ))}
      </div>
    </Panel>
  );
}
