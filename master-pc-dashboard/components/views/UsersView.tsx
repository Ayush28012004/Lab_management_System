"use client";

import { useState } from "react";
import Panel from "@/components/Panel";
import Pill from "@/components/Pill";
import { LabUser, UserRole } from "@/lib/types";

export default function UsersView({
  users,
  onCreate,
  onReset,
  onDelete,
}: {
  users: LabUser[];
  onCreate: (name: string, user: string, role: UserRole) => void;
  onReset: (user: LabUser) => void;
  onDelete: (index: number) => void;
}) {
  const [name, setName] = useState("");
  const [username, setUsername] = useState("");
  const [role, setRole] = useState<UserRole>("Student");

  const handleCreate = () => {
    onCreate(name.trim(), username.trim(), role);
    setName("");
    setUsername("");
  };

  return (
    <>
      <Panel title="New account">
        <div className="flex gap-2 mb-4 flex-wrap">
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="full name"
            className="font-sans text-[12.5px] px-2.5 py-2 border border-line-strong bg-panel"
          />
          <input
            type="text"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="username"
            className="font-sans text-[12.5px] px-2.5 py-2 border border-line-strong bg-panel"
          />
          <select
            value={role}
            onChange={(e) => setRole(e.target.value as UserRole)}
            className="font-sans text-[12.5px] px-2.5 py-2 border border-line-strong bg-panel"
          >
            <option>Student</option>
            <option>Admin</option>
          </select>
          <button
            onClick={handleCreate}
            className="bg-accent border border-accent text-white px-[13px] py-[7px] text-[12.5px] font-medium hover:bg-accent-dark"
          >
            Create account
          </button>
        </div>
      </Panel>

      <Panel title="All accounts">
        <table className="w-full border-collapse text-[13px]">
          <thead>
            <tr>
              {["Name", "Username", "Role", "Status", "Last login", "Actions"].map(
                (h) => (
                  <th
                    key={h}
                    className="text-left text-[11px] uppercase tracking-[0.06em] text-ink-soft font-semibold px-2.5 py-2 border-b-[1.5px] border-ink"
                  >
                    {h}
                  </th>
                ),
              )}
            </tr>
          </thead>
          <tbody className="[&>tr:last-child>td]:border-b-0">
            {users.map((u, i) => (
              <tr key={u.user}>
                <td className="px-2.5 py-2.5 border-b border-line align-middle">
                  {u.name}
                </td>
                <td className="px-2.5 py-2.5 border-b border-line align-middle font-mono">
                  {u.user}
                </td>
                <td className="px-2.5 py-2.5 border-b border-line align-middle">
                  {u.role}
                </td>
                <td className="px-2.5 py-2.5 border-b border-line align-middle">
                  <Pill
                    tone={u.status === "active" ? "online" : "offline"}
                    label={u.status}
                  />
                </td>
                <td className="px-2.5 py-2.5 border-b border-line align-middle text-ink-faint">
                  {u.last}
                </td>
                <td className="px-2.5 py-2.5 border-b border-line align-middle">
                  <div className="flex gap-1.5">
                    <button
                      onClick={() => onReset(u)}
                      className="border border-line-strong bg-panel text-ink px-[13px] py-[7px] text-[12.5px] font-medium hover:bg-ink hover:text-white"
                    >
                      Reset password
                    </button>
                    <button
                      onClick={() => onDelete(i)}
                      className="border border-line-strong bg-panel text-ink px-[13px] py-[7px] text-[12.5px] font-medium hover:bg-ink hover:text-white"
                    >
                      Delete
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>
    </>
  );
}
