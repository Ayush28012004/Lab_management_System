import { ViewId } from "@/lib/types";

const NAV_ITEMS: { id: ViewId; label: string }[] = [
  { id: "overview", label: "Overview" },
  { id: "pcs", label: "Lab PCs" },
  { id: "tiles", label: "Tile Control" },
  { id: "software", label: "Software Push" },
  { id: "users", label: "Users" },
];

export default function Sidebar({
  activeView,
  onSelect,
}: {
  activeView: ViewId;
  onSelect: (view: ViewId) => void;
}) {
  return (
    <aside className="bg-sidebar text-sidebar-text py-[22px] flex flex-col sticky top-0 h-screen">
      <div className="px-5 pb-5 border-b border-sidebar-line mb-3.5">
        <div className="font-mono text-[11px] tracking-[0.06em] text-sidebar-id">
          MASTER-00 · CS-LAB-4B
        </div>
        <h1 className="text-[17px] mt-1 mb-0.5 font-semibold tracking-[0.01em]">
          Lab Control
        </h1>
        <div className="text-xs text-sidebar-text-faint">
          admin session — j.rao
        </div>
      </div>

      <nav className="flex-1">
        {NAV_ITEMS.map((item) => {
          const isActive = item.id === activeView;
          return (
            <div
              key={item.id}
              onClick={() => onSelect(item.id)}
              className={`flex items-center gap-2.5 px-5 py-2.5 text-[13.5px] cursor-pointer border-l-[3px] transition-colors ${
                isActive
                  ? "bg-sidebar-hover text-white border-l-accent"
                  : "text-sidebar-text-dim border-l-transparent hover:bg-sidebar-hover hover:text-white"
              }`}
            >
              <span className="w-1.5 h-1.5 bg-current opacity-50" />
              {item.label}
            </div>
          );
        })}
      </nav>

      <div className="px-5 pt-3.5 border-t border-sidebar-line text-[11.5px] text-sidebar-text-faint font-mono">
        v0.1 · LAN 10.20.4.0/24
      </div>
    </aside>
  );
}
