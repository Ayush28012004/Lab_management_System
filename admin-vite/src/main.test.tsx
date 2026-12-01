import { describe, expect, it } from "vitest";
import type { Workstation } from "./workstations";

describe("admin dashboard", () => {
  it("uses the live workstation response shape", () => {
    const workstation: Workstation = {
      hostname: "TEST-WORKSTATION-01",
      status: "online",
      ip_address: "10.0.0.5",
      operating_system: "Windows 11",
      student_id: "student-1",
      student_name: "Student One",
      active_application: "LabClient",
      cpu_percent: 10,
      memory_percent: 20,
      last_heartbeat_at: new Date().toISOString(),
      shell_state: "student_session",
      shell_state_changed_at: new Date().toISOString(),
    };
    expect(workstation.student_id).toBe("student-1");
    expect(workstation.status).toBe("online");
  });
});
