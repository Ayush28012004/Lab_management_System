import {
  ActivityEntry,
  LabUser,
  Pc,
  SoftwarePackage,
  Tile,
  ViewId,
  ViewMeta,
} from "./types";

const FIRST_NAMES = [
  "Aarav",
  "Meera",
  "Kabir",
  "Sana",
  "Rohan",
  "Divya",
  "Imran",
  "Priya",
  "Yusuf",
  "Neha",
  "Arjun",
  "Fatima",
  "Vikram",
  "Anaya",
  "Karan",
  "Zoya",
];

export function generatePcs(): Pc[] {
  return Array.from({ length: 24 }, (_, i) => {
    const idx = i + 1;
    const r = Math.random();
    const status = r < 0.83 ? "online" : r < 0.92 ? "pending" : "offline";
    const user =
      status === "online"
        ? `${FIRST_NAMES[Math.floor(Math.random() * FIRST_NAMES.length)]}.${100 + idx}`
        : null;
    return {
      id: `LAB-${String(idx).padStart(2, "0")}`,
      status,
      user,
      ip: `10.20.4.${10 + idx}`,
      lastCheckin:
        status === "offline"
          ? `${Math.floor(Math.random() * 40) + 2}m ago`
          : "now",
    } as Pc;
  });
}

export const initialTiles: Tile[] = [
  {
    name: "Terminal",
    letter: "T",
    desc: "Program execution and environment setup",
    active: true,
    installed: 24,
  },
  {
    name: "VS Code",
    letter: "C",
    desc: "Code editor for coursework",
    active: true,
    installed: 24,
  },
  {
    name: "Text Editor",
    letter: "E",
    desc: "Lightweight plain-text editing",
    active: true,
    installed: 24,
  },
  {
    name: "Files",
    letter: "F",
    desc: "Temporary session storage space",
    active: true,
    installed: 24,
  },
  {
    name: "GIMP",
    letter: "G",
    desc: "Raster image editing",
    active: false,
    installed: 0,
  },
  {
    name: "Blender",
    letter: "B",
    desc: "3D modelling for the graphics elective",
    active: false,
    installed: 0,
  },
];

export const initialSoftware: SoftwarePackage[] = [
  {
    name: "GIMP 2.10",
    desc: "Image editor — requested by graphics elective",
    state: "available",
    progress: 0,
    tile: "GIMP",
  },
  {
    name: "Blender 4.2",
    desc: "3D modelling suite",
    state: "available",
    progress: 0,
    tile: "Blender",
  },
  {
    name: "Python 3.12",
    desc: "Runtime + pip, baseline for Terminal tile",
    state: "installed",
    progress: 100,
    tile: null,
  },
];

export const initialUsers: LabUser[] = [
  {
    name: "Aarav Mehta",
    user: "aarav.m",
    role: "Student",
    status: "active",
    last: "Today, 9:12 AM",
  },
  {
    name: "Sana Iqbal",
    user: "sana.i",
    role: "Student",
    status: "active",
    last: "Today, 9:04 AM",
  },
  {
    name: "Rohan Das",
    user: "rohan.d",
    role: "Student",
    status: "locked",
    last: "3 days ago",
  },
  {
    name: "J. Rao",
    user: "j.rao",
    role: "Admin",
    status: "active",
    last: "Now",
  },
];

export const initialActivity: ActivityEntry[] = [
  { t: "09:12", m: "aarav.m logged in on LAB-03" },
  { t: "09:04", m: "sana.i logged in on LAB-07" },
  { t: "08:55", m: 'Tile "VS Code" activated lab-wide by j.rao' },
  { t: "08:40", m: "LAB-14 went offline (no check-in)" },
  { t: "08:20", m: "Python 3.12 install completed on 24/24 PCs" },
];

export const viewMeta: Record<ViewId, ViewMeta> = {
  overview: { title: "Overview", desc: "Lab-wide status at a glance" },
  pcs: {
    title: "Lab PCs",
    desc: "24 stations · status, session, and remote controls",
  },
  tiles: {
    title: "Tile Control",
    desc: "Choose which tools appear on the student login screen",
  },
  software: {
    title: "Software Push",
    desc: "Deploy an install to every connected lab PC",
  },
  users: {
    title: "Users",
    desc: "Create accounts, reset passwords, remove access",
  },
};
