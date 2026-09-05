export type PcStatus = "online" | "pending" | "offline";

export interface Pc {
  id: string;
  status: PcStatus;
  user: string | null;
  ip: string;
  lastCheckin: string;
}

export interface Tile {
  name: string;
  letter: string;
  desc: string;
  active: boolean;
  installed: number;
}

export type SoftwareState = "available" | "pushing" | "installed";

export interface SoftwarePackage {
  name: string;
  desc: string;
  state: SoftwareState;
  progress: number;
  tile: string | null;
}

export type UserRole = "Student" | "Admin";
export type UserStatus = "active" | "locked";

export interface LabUser {
  name: string;
  user: string;
  role: UserRole;
  status: UserStatus;
  last: string;
}

export interface ActivityEntry {
  t: string;
  m: string;
}

export type ViewId = "overview" | "pcs" | "tiles" | "software" | "users";

export interface ViewMeta {
  title: string;
  desc: string;
}
