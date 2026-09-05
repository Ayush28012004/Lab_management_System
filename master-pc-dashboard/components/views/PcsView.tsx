import Pill from "@/components/Pill";
import { Pc } from "@/lib/types";

export default function PcsView({
  pcs,
  search,
  onSearchChange,
  onLock,
  onRestart,
  onView,
}: {
  pcs: Pc[];
  search: string;
  onSearchChange: (value: string) => void;
  onLock: (pc: Pc) => void;
  onRestart: (pc: Pc) => void;
  onView: (pc: Pc) => void;
}) {
  const f = search.toLowerCase();
  const filtered = pcs.filter(
    (p) =>
      !f ||
      p.id.toLowerCase().includes(f) ||
      (p.user || "").toLowerCase().includes(f) ||
      p.ip.includes(f),
  );

  return (
    <>
      <div className="flex gap-2.5 mb-4 items-center">
        <input
          type="text"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="filter by ID, user, or IP..."
          className="font-mono text-[12.5px] px-2.5 py-2 border border-line-strong bg-panel flex-1 max-w-[280px] focus:outline-2 focus:outline-accent focus:-outline-offset-1"
        />
        <span className="text-ink-faint font-mono text-xs">
          {filtered.length} of 24 shown
        </span>
      </div>

      <div className="grid gap-3.5" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(230px, 1fr))" }}>
        {filtered.map((pc) => {
          const pillLabel =
            pc.status === "online"
              ? "online"
              : pc.status === "pending"
                ? "installing"
                : "offline";
          return (
            <div
              key={pc.id}
              className="border border-line-strong bg-panel p-[13px_14px] relative"
            >
              <div className="flex justify-between items-center mb-2">
                <span className="font-mono font-semibold text-[13px]">
                  {pc.id}
                </span>
                <Pill tone={pc.status} label={pillLabel} />
              </div>
              <dl className="m-0 mb-2.5 text-xs">
                <div className="flex justify-between py-0.5">
                  <dt className="text-ink-faint">User</dt>
                  <dd className="m-0 font-mono">{pc.user || "—"}</dd>
                </div>
                <div className="flex justify-between py-0.5">
                  <dt className="text-ink-faint">IP</dt>
                  <dd className="m-0 font-mono">{pc.ip}</dd>
                </div>
                <div className="flex justify-between py-0.5">
                  <dt className="text-ink-faint">Check-in</dt>
                  <dd className="m-0 font-mono">{pc.lastCheckin}</dd>
                </div>
              </dl>
              <div className="flex gap-1.5">
                <button
                  onClick={() => onLock(pc)}
                  className="flex-1 px-1 py-1.5 text-[11px] border border-line-strong bg-panel text-ink hover:bg-ink hover:text-white"
                >
                  Lock
                </button>
                <button
                  onClick={() => onRestart(pc)}
                  className="flex-1 px-1 py-1.5 text-[11px] border border-line-strong bg-panel text-ink hover:bg-ink hover:text-white"
                >
                  Restart
                </button>
                <button
                  onClick={() => onView(pc)}
                  disabled={pc.status === "offline"}
                  className="flex-1 px-1 py-1.5 text-[11px] border border-line-strong bg-panel text-ink hover:enabled:bg-ink hover:enabled:text-white disabled:opacity-45 disabled:cursor-not-allowed"
                >
                  View
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </>
  );
}
