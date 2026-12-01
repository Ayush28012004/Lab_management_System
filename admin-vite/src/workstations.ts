export type Workstation = {
  hostname: string;
  status: string;
  ip_address: string;
  operating_system: string;
  student_id: string;
  student_name: string;
  active_application: string;
  cpu_percent: number;
  memory_percent: number;
  last_heartbeat_at: string | null;
  shell_state: string;
  shell_state_changed_at: string | null;
};
