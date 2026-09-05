import Panel from "@/components/Panel";
import StatCard from "@/components/StatCard";
import { ActivityEntry, Pc, SoftwarePackage, Tile } from "@/lib/types";

export default function OverviewView({
  pcs,
  tiles,
  software,
  activity,
  onSelectPc,
}: {
  pcs: Pc[];
  tiles: Tile[];
  software: SoftwarePackage[];
  activity: ActivityEntry[];
  onSelectPc: (pcId: string) => void;
}) {
  const online = pcs.filter((p) => p.status === "online").length;
  const activeStudents = pcs.filter((p) => p.user).length;
  const pending =
    software.filter((s) => s.state === "pushing").length +
    pcs.filter((p) => p.status === "pending").length;
  const activeTiles = tiles.filter((t) => t.active).length;

  return (
    <>
      <div className="grid grid-cols-4 gap-4 mb-5">
        <StatCard value={`${online}/24`} label="PCs online" tone="online" />
        <StatCard value={activeStudents} label="Active students" />
        <StatCard value={pending} label="Pending installs" tone="amber" />
        <StatCard value={`${activeTiles}/${tiles.length}`} label="Tiles activated" />
      </div>

      <Panel title="Lab floor — 24 stations">
        <div className="grid grid-cols-6 gap-2">
          {pcs.map((pc) => (
            <button
              key={pc.id}
              onClick={() => onSelectPc(pc.id)}
              title={`${pc.id}${pc.user ? ` — ${pc.user}` : " — unassigned"}`}
              className={`aspect-square border flex flex-col items-center justify-center font-mono text-[10.5px] text-ink-soft bg-panel hover:outline hover:outline-2 hover:outline-ink hover:-outline-offset-2 ${
                pc.status === "online"
                  ? "border-green"
                  : pc.status === "pending"
                    ? "border-amber"
                    : "bg-[#F1F2F4] text-ink-faint border-line-strong"
              }`}
            >
              <div
                className={`font-semibold text-xs ${
                  pc.status === "online"
                    ? "text-green"
                    : pc.status === "pending"
                      ? "text-amber"
                      : "text-ink"
                }`}
              >
                {pc.id.split("-")[1]}
              </div>
              <div>
                {pc.user
                  ? pc.user.split(".")[0]
                  : pc.status === "offline"
                    ? "offline"
                    : "—"}
              </div>
            </button>
          ))}
        </div>
      </Panel>

      <Panel title="Recent activity">
        <ul className="list-none m-0 p-0">
          {activity.map((a, i) => (
            <li
              key={i}
              className="flex gap-3 py-2 text-[13px] border-b border-dashed border-line last:border-b-0"
            >
              <span className="font-mono text-[11px] text-ink-faint whitespace-nowrap pt-px">
                {a.t}
              </span>
              <span>{a.m}</span>
            </li>
          ))}
        </ul>
      </Panel>
    </>
  );
}
