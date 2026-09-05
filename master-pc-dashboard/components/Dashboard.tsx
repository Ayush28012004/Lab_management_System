"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Sidebar from "@/components/Sidebar";
import Topbar from "@/components/Topbar";
import Toast from "@/components/Toast";
import OverviewView from "@/components/views/OverviewView";
import PcsView from "@/components/views/PcsView";
import TilesView from "@/components/views/TilesView";
import SoftwareView from "@/components/views/SoftwareView";
import UsersView from "@/components/views/UsersView";
import { useToast } from "@/lib/useToast";
import {
  generatePcs,
  initialActivity,
  initialSoftware,
  initialTiles,
  initialUsers,
  viewMeta,
} from "@/lib/initialData";
import { LabUser, Pc, UserRole, ViewId } from "@/lib/types";

export default function Dashboard() {
  const [view, setView] = useState<ViewId>("overview");
  const [pcs] = useState<Pc[]>(() => generatePcs());
  const [pcSearch, setPcSearch] = useState("");
  const [tiles, setTiles] = useState(initialTiles);
  const [software, setSoftware] = useState(initialSoftware);
  const [users, setUsers] = useState<LabUser[]>(initialUsers);
  const [activity, setActivity] = useState(initialActivity);
  const { message, showToast } = useToast();
  const pushTimers = useRef<Record<number, ReturnType<typeof setInterval>>>({});

  useEffect(() => {
    const timers = pushTimers.current;
    return () => {
      Object.values(timers).forEach(clearInterval);
    };
  }, []);

  const logActivity = useCallback((msg: string) => {
    const now = new Date();
    const t = now.toTimeString().slice(0, 5);
    setActivity((prev) => [{ t, m: msg }, ...prev].slice(0, 8));
  }, []);

  // ---------- PCs ----------
  const handleSelectPc = (pcId: string) => {
    setView("pcs");
    setPcSearch(pcId);
  };
  const handleLockPc = (pc: Pc) => {
    showToast(`${pc.id} session locked`);
    logActivity(`${pc.id} locked by j.rao`);
  };
  const handleRestartPc = (pc: Pc) => {
    showToast(`${pc.id} restart command sent`);
    logActivity(`Restart sent to ${pc.id}`);
  };
  const handleViewPc = (pc: Pc) => {
    showToast(`Opening remote view of ${pc.id}...`);
  };

  // ---------- Tiles ----------
  const handleToggleTile = (index: number) => {
    const tile = tiles[index];
    if (tile.installed === 0) {
      showToast(`${tile.name} must be pushed to PCs before it can be activated`);
      return;
    }
    setTiles((prev) =>
      prev.map((t, i) => (i === index ? { ...t, active: !t.active } : t)),
    );
    logActivity(
      `Tile "${tile.name}" ${!tile.active ? "activated" : "deactivated"} lab-wide by j.rao`,
    );
  };

  // ---------- Software ----------
  const handlePushSoftware = (index: number) => {
    const pkg = software[index];
    setSoftware((prev) =>
      prev.map((s, i) => (i === index ? { ...s, state: "pushing" } : s)),
    );
    logActivity(`Pushing ${pkg.name} to 24 lab PCs`);

    const iv = setInterval(() => {
      setSoftware((prev) => {
        const next = [...prev];
        const current = next[index];
        if (!current || current.state !== "pushing") {
          clearInterval(iv);
          return prev;
        }
        const progress = Math.min(
          100,
          current.progress + 10 + Math.floor(Math.random() * 15),
        );
        if (progress >= 100) {
          clearInterval(iv);
          delete pushTimers.current[index];
          logActivity(`${current.name} install completed on 24/24 PCs`);
          next[index] = { ...current, progress: 100, state: "installed" };
        } else {
          next[index] = { ...current, progress };
        }
        return next;
      });
    }, 350);
    pushTimers.current[index] = iv;
  };

  const handleActivateSoftware = (index: number) => {
    const pkg = software[index];
    if (!pkg.tile) return;
    setTiles((prev) =>
      prev.map((t) => (t.name === pkg.tile ? { ...t, installed: 24 } : t)),
    );
    showToast(`${pkg.name} ready — activate it from Tile Control`);
    logActivity(`${pkg.name} installed and ready to activate`);
    setTimeout(() => showToast("Go to Tile Control to switch it on for students"), 100);
  };

  // ---------- Users ----------
  const handleCreateUser = (name: string, user: string, role: UserRole) => {
    if (!name || !user) {
      showToast("Enter a name and username first");
      return;
    }
    setUsers((prev) => [
      ...prev,
      { name, user, role, status: "active", last: "—" },
    ]);
    showToast(`Account created for ${user}`);
    logActivity(`${user} account created (${role}) by j.rao`);
  };
  const handleResetPassword = (u: LabUser) => {
    showToast(`Temporary password sent for ${u.user}`);
    logActivity(`Password reset for ${u.user}`);
  };
  const handleDeleteUser = (index: number) => {
    const u = users[index];
    setUsers((prev) => prev.filter((_, i) => i !== index));
    showToast(`${u.user} account deleted`);
    logActivity(`${u.user} account deleted by j.rao`);
  };

  return (
    <div className="grid min-h-screen" style={{ gridTemplateColumns: "220px 1fr" }}>
      <Sidebar activeView={view} onSelect={setView} />

      <main className="px-[34px] pt-[26px] pb-[60px]">
        <Topbar meta={viewMeta[view]} />

        {view === "overview" && (
          <OverviewView
            pcs={pcs}
            tiles={tiles}
            software={software}
            activity={activity}
            onSelectPc={handleSelectPc}
          />
        )}
        {view === "pcs" && (
          <PcsView
            pcs={pcs}
            search={pcSearch}
            onSearchChange={setPcSearch}
            onLock={handleLockPc}
            onRestart={handleRestartPc}
            onView={handleViewPc}
          />
        )}
        {view === "tiles" && (
          <TilesView tiles={tiles} onToggle={handleToggleTile} />
        )}
        {view === "software" && (
          <SoftwareView
            software={software}
            onPush={handlePushSoftware}
            onActivate={handleActivateSoftware}
          />
        )}
        {view === "users" && (
          <UsersView
            users={users}
            onCreate={handleCreateUser}
            onReset={handleResetPassword}
            onDelete={handleDeleteUser}
          />
        )}
      </main>

      <Toast message={message} />
    </div>
  );
}
