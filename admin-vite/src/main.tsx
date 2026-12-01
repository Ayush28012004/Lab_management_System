import { FormEvent, StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import "./styles.css";
import type { Workstation } from "./workstations";

const apiUrl = import.meta.env.VITE_MASTER_HTTP_URL ?? "http://localhost:8080";
const secureProvisioningEnabled = apiUrl.startsWith("https://");

type Student = { student_id: string; full_name: string; active: boolean };

type Tool = {
  id: string;
  display_name: string;
  launch_command: string;
  install_command: string;
  activated: boolean;
};

type WorkstationEvent = {
  hostname: string;
  event_type: string;
  details: unknown;
  occurred_at: string;
};

function formatUtc(value: string | null) {
  if (!value) return "Not reported";
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime())
    ? "Invalid timestamp"
    : `${parsed.toISOString().replace("T", " ").replace("Z", " UTC")}`;
}

function App() {
  const [adminId, setAdminId] = useState("");
  const [adminPassword, setAdminPassword] = useState("");
  const [sessionId, setSessionId] = useState("");
  const [message, setMessage] = useState("");

  const [students, setStudents] = useState<Student[]>([]);
  const [tools, setTools] = useState<Tool[]>([]);
  const [workstations, setWorkstations] = useState<Workstation[]>([]);
  const [workstationEvents, setWorkstationEvents] = useState<WorkstationEvent[]>([]);
  const [workstationEventsError, setWorkstationEventsError] = useState("");
  const [masterTotpEnabled, setMasterTotpEnabled] = useState(false);
  const [masterSecurityError, setMasterSecurityError] = useState("");
  const [totpSetup, setTotpSetup] = useState<{ secret: string; otpauth_uri: string } | null>(null);
  const [totpSetupPassword, setTotpSetupPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [currentMasterPassword, setCurrentMasterPassword] = useState("");
  const [newMasterPassword, setNewMasterPassword] = useState("");
  const [showPasswordReset, setShowPasswordReset] = useState(false);
  const [resetTotpCode, setResetTotpCode] = useState("");
  const [resetMasterPasswordValue, setResetMasterPasswordValue] = useState("");

  // Student creation state
  const [studentId, setStudentId] = useState("");
  const [studentName, setStudentName] = useState("");
  const [studentPassword, setStudentPassword] = useState("");

  // Student password reset state
  const [resetTargetId, setResetTargetId] = useState<string | null>(null);
  const [newStudentPassword, setNewStudentPassword] = useState("");

  // Tool creation state
  const [toolName, setToolName] = useState("");
  const [toolLaunch, setToolLaunch] = useState("");
  const [toolInstall, setToolInstall] = useState("");

  // Workstation registration state
  const [newHostname, setNewHostname] = useState("");

  // Broadcast & per-PC install selection
  const [broadcastTool, setBroadcastTool] = useState("");
  const [selectedTools, setSelectedTools] = useState<Record<string, string>>({});

  async function login(event: FormEvent) {
    event.preventDefault();
    setMessage("Signing in...");
    try {
      const response = await fetch(`${apiUrl}/api/admin/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ admin_id: adminId, password: adminPassword }),
      });
      if (!response.ok) {
        setMessage("Invalid administrator credentials.");
        return;
      }
      const data = (await response.json()) as { session_id: string };
      setSessionId(data.session_id);
      setMessage("Administrator authenticated.");
    } catch {
      setMessage("Unable to reach the Master backend. Start the Go service and try again.");
    }
  }

  async function loadStudents() {
    try {
      const response = await fetch(`${apiUrl}/api/admin/students`, {
        headers: { "X-Admin-Session": sessionId },
      });
      if (response.ok) {
        setStudents((await response.json()) as Student[]);
      }
    } catch {
      // silent polling error
    }
  }

  async function loadTools() {
    try {
      const response = await fetch(`${apiUrl}/api/admin/tools`, {
        headers: { "X-Admin-Session": sessionId },
      });
      if (response.ok) {
        setTools((await response.json()) as Tool[]);
      }
    } catch {
      // silent polling error
    }
  }

  async function loadWorkstations() {
    try {
      const response = await fetch(`${apiUrl}/api/admin/workstations`, {
        headers: { "X-Admin-Session": sessionId },
      });
      if (response.ok) {
        setWorkstations((await response.json()) as Workstation[]);
      }
    } catch {
      // silent polling error
    }
  }

  async function loadWorkstationEvents() {
    try {
      const response = await fetch(`${apiUrl}/api/admin/workstation-events`, {
        headers: { "X-Admin-Session": sessionId },
      });
      if (!response.ok) {
        setWorkstationEventsError(await response.text());
        return;
      }
      setWorkstationEvents((await response.json()) as WorkstationEvent[]);
      setWorkstationEventsError("");
    } catch (error) {
      setWorkstationEventsError(
        error instanceof Error ? error.message : "Unable to load workstation event history."
      );
    }
  }

  async function loadMasterSecurity() {
    try {
      const response = await fetch(`${apiUrl}/api/admin/master/security`, {
        headers: { "X-Admin-Session": sessionId },
      });
      if (!response.ok) {
        setMasterSecurityError(await response.text());
        return;
      }
      const data = (await response.json()) as { totp_enabled: boolean };
      setMasterTotpEnabled(data.totp_enabled);
      setMasterSecurityError("");
    } catch (error) {
      setMasterSecurityError(
        error instanceof Error ? error.message : "Unable to load Master security status."
      );
    }
  }

  useEffect(() => {
    if (!sessionId) return;
    void loadStudents();
    void loadTools();
    void loadWorkstations();
    void loadWorkstationEvents();
    void loadMasterSecurity();

    const timer = window.setInterval(() => {
      void loadStudents();
      void loadTools();
      void loadWorkstations();
      void loadWorkstationEvents();
    }, 3000);
    return () => window.clearInterval(timer);
  }, [sessionId]);

  async function beginTOTPSetup(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`${apiUrl}/api/admin/master/totp/enroll`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        current_password: totpSetupPassword,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setTotpSetup((await response.json()) as { secret: string; otpauth_uri: string });
    setTotpSetupPassword("");
    setMessage("Authenticator setup started. Add the secret to your authenticator app, then verify a current code.");
  }

  async function verifyTOTPSetup(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`${apiUrl}/api/admin/master/totp/verify`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ admin_session_id: sessionId, code: totpCode }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setTotpSetup(null);
    setTotpCode("");
    setMasterTotpEnabled(true);
    setMessage("Authenticator recovery is enabled for the Master.");
  }

  async function changeMasterPassword(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`${apiUrl}/api/admin/master/password/change`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        current_password: currentMasterPassword,
        new_password: newMasterPassword,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setAdminPassword(newMasterPassword);
    setCurrentMasterPassword("");
    setNewMasterPassword("");
    setMessage("Master password changed. Use the new Master credentials for teacher exit on every student PC.");
  }

  async function resetMasterPassword(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`${apiUrl}/api/admin/master/password/reset`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_id: adminId,
        code: resetTotpCode,
        new_password: resetMasterPasswordValue,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setAdminPassword(resetMasterPasswordValue);
    setResetTotpCode("");
    setResetMasterPasswordValue("");
    setShowPasswordReset(false);
    setMessage("Master password reset. Sign in with the new password.");
  }

  async function createStudent(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`${apiUrl}/api/admin/students`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        student_id: studentId,
        full_name: studentName,
        password: studentPassword,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setMessage(`Student ${studentId} created.`);
    setStudentId("");
    setStudentName("");
    setStudentPassword("");
    await loadStudents();
  }

  async function deleteStudent(targetStudentId: string) {
    if (!confirm(`Are you sure you want to delete student "${targetStudentId}"?`)) return;
    const response = await fetch(`${apiUrl}/api/admin/students/delete`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        student_id: targetStudentId,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setMessage(`Student ${targetStudentId} deleted.`);
    await loadStudents();
  }

  async function submitPasswordReset(targetStudentId: string) {
    if (!newStudentPassword) {
      alert("Please enter a new password.");
      return;
    }
    const response = await fetch(`${apiUrl}/api/admin/students/reset-password`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        student_id: targetStudentId,
        new_password: newStudentPassword,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setMessage(`Password reset for ${targetStudentId}.`);
    setResetTargetId(null);
    setNewStudentPassword("");
  }

  async function createTool(event: FormEvent) {
    event.preventDefault();
    const response = await fetch(`${apiUrl}/api/admin/tools`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        display_name: toolName,
        launch_command: toolLaunch,
        install_command: toolInstall,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setMessage(`Tool "${toolName}" added to catalogue.`);
    setToolName("");
    setToolLaunch("");
    setToolInstall("");
    await loadTools();
  }

  async function toggleTool(toolId: string) {
    const response = await fetch(`${apiUrl}/api/admin/tools/toggle`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        tool_id: toolId,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setMessage("Tool activation toggled.");
    await loadTools();
  }

  async function deleteTool(toolId: string, name: string) {
    if (!confirm(`Are you sure you want to remove "${name}" from the catalogue?`)) return;
    const response = await fetch(`${apiUrl}/api/admin/tools/delete`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        tool_id: toolId,
      }),
    });
    if (!response.ok) {
      setMessage(await response.text());
      return;
    }
    setMessage(`Tool "${name}" removed from catalogue.`);
    await loadTools();
  }

  async function provisionWorkstation(event: FormEvent) {
    event.preventDefault();
    try {
      const response = await fetch(`${apiUrl}/api/admin/workstations/provision`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ admin_session_id: sessionId, hostname: newHostname }),
      });
      if (!response.ok) {
        setMessage(await response.text());
        return;
      }
      if (!response.headers.get("content-type")?.includes("application/zip")) {
        setMessage("The Master response was not a ZIP. Check secure provisioning settings and server logs.");
        return;
      }
      const blob = await response.blob();
      if (blob.size === 0) {
        setMessage("The Master returned an empty setup ZIP.");
        return;
      }
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `${newHostname}-lab-agent.zip`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      setMessage(
        `Setup bundle downloaded for ${newHostname}. The browser saves it in its configured location; use the repository-root "student pc bundles" folder.`
      );
      setNewHostname("");
    } catch (error) {
      const detail = error instanceof Error ? ` ${error.message}` : "";
      setMessage(`Unable to download the provisioning bundle. Verify the Master is running in secure mode and this browser trusts the Master CA certificate.${detail}`);
    }
  }

  async function sendCommand(hostname: string, command: string, toolId = "") {
    const response = await fetch(`${apiUrl}/api/admin/workstations/command`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        admin_session_id: sessionId,
        hostname,
        command,
        tool_id: toolId,
      }),
    });
    if (response.ok) {
      setMessage(
        hostname === "ALL"
          ? `Broadcast "${command}" queued for all workstations.`
          : `Command "${command}" queued for ${hostname}.`
      );
    } else {
      setMessage(await response.text());
    }
  }

  async function fullRevertWorkstation(hostname: string) {
    const confirmed = confirm(
      `Completely remove Lab Management from ${hostname}? This clears Shell Launcher, disables the kiosk account, removes the agent, client, and workstation certificate, then restarts to normal Windows sign-in. Student records on the Master are not deleted.`
    );
    if (!confirmed) return;
    await sendCommand(hostname, "full_uninstall");
  }

  if (!sessionId) {
    return (
      <main className="auth-page">
        <form className="auth-card" onSubmit={login}>
          <p className="eyebrow">MASTER PC</p>
          <h1>Administrator Sign In</h1>
          <p className="muted">
            Authenticated control point for the entire computer lab.
          </p>
          <label>
            Administrator ID
            <input
              value={adminId}
              onChange={(e) => setAdminId(e.target.value)}
              required
            />
          </label>
          <label>
            Password
            <input
              type="password"
              value={adminPassword}
              onChange={(e) => setAdminPassword(e.target.value)}
              required
            />
          </label>
          <button type="submit">Sign in to Lab Control</button>
          <button
            type="button"
            className="secondary"
            onClick={() => setShowPasswordReset(!showPasswordReset)}
          >
            Forgot Master password?
          </button>
          {message && <p className="message">{message}</p>}
        </form>
        {showPasswordReset && (
          <form className="auth-card" onSubmit={resetMasterPassword}>
            <p className="eyebrow">MASTER ACCOUNT RECOVERY</p>
            <h2>Reset Master password</h2>
            <p className="muted">
              This requires the authenticator configured on the Master. If it is unavailable, use the local Windows Administrator account on the Master PC.
            </p>
            <label>
              Master ID
              <input value={adminId} onChange={(e) => setAdminId(e.target.value)} required />
            </label>
            <label>
              Authenticator code
              <input
                inputMode="numeric"
                autoComplete="one-time-code"
                value={resetTotpCode}
                onChange={(e) => setResetTotpCode(e.target.value)}
                minLength={6}
                maxLength={6}
                required
              />
            </label>
            <label>
              New Master password (at least 12 characters)
              <input
                type="password"
                value={resetMasterPasswordValue}
                onChange={(e) => setResetMasterPasswordValue(e.target.value)}
                minLength={12}
                required
              />
            </label>
            <button type="submit">Reset Master password</button>
            <button type="button" className="secondary" onClick={() => setShowPasswordReset(false)}>
              Cancel
            </button>
          </form>
        )}
      </main>
    );
  }

  return (
    <main className="page">
      <header>
        <div>
          <p className="eyebrow">MASTER PC CONTROL CENTER</p>
          <h1>Lab Management System</h1>
        </div>
        <span className="connection">Administrator Session Active</span>
      </header>

      {message && <p className="message">{message}</p>}

      <section className="panel two-column">
        <div>
          <p className="eyebrow">MASTER CREDENTIALS & RECOVERY</p>
          <h2>Shared Master exit credentials</h2>
          <p className="muted">
            These Master ID and password credentials are checked online when staff request Windows sign-in from any student PC. Changing the password updates the shared credentials for every connected PC.
          </p>
          <p>
            Authenticator recovery:{" "}
            <strong>{masterTotpEnabled ? "Enabled" : "Not configured"}</strong>
          </p>
          {masterSecurityError && <p className="message" role="alert">{masterSecurityError}</p>}

          {!masterTotpEnabled && !totpSetup && (
            <form onSubmit={beginTOTPSetup}>
              <h3>Set up authenticator recovery</h3>
              <p className="muted">
                Use an authenticator app to generate recovery codes if the Master password is forgotten.
              </p>
              <label>
                Confirm current Master password
                <input
                  type="password"
                  value={totpSetupPassword}
                  onChange={(e) => setTotpSetupPassword(e.target.value)}
                  required
                />
              </label>
              <button type="submit">Generate authenticator setup</button>
            </form>
          )}

          {totpSetup && (
            <form onSubmit={verifyTOTPSetup}>
              <h3>Finish authenticator setup</h3>
              <p className="muted">Add this secret manually in your authenticator app:</p>
              <p><code>{totpSetup.secret}</code></p>
              <details>
                <summary>Show setup URI</summary>
                <code>{totpSetup.otpauth_uri}</code>
              </details>
              <label>
                Current six-digit authenticator code
                <input
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  value={totpCode}
                  onChange={(e) => setTotpCode(e.target.value)}
                  minLength={6}
                  maxLength={6}
                  required
                />
              </label>
              <button type="submit">Verify and enable recovery</button>
            </form>
          )}
        </div>

        <form onSubmit={changeMasterPassword}>
          <h3>Change shared Master password</h3>
          <label>
            Current Master password
            <input
              type="password"
              value={currentMasterPassword}
              onChange={(e) => setCurrentMasterPassword(e.target.value)}
              required
            />
          </label>
          <label>
            New Master password (at least 12 characters)
            <input
              type="password"
              value={newMasterPassword}
              onChange={(e) => setNewMasterPassword(e.target.value)}
              minLength={12}
              required
            />
          </label>
          <button type="submit">Change Master password</button>
        </form>
      </section>

      {/* Broadcast Lab-Wide Controls */}
      <section className="panel broadcast-panel">
        <p className="eyebrow">SCALE & BROADCAST</p>
        <h2>Lab-Wide Controls (All 20+ PCs)</h2>
        <p className="muted">
          Execute an action instantaneously across all registered workstations in the lab.
        </p>
        <div className="broadcast-grid">
          <button type="button" onClick={() => void sendCommand("ALL", "lock")}>
            🔒 Lock All PCs
          </button>
          <button type="button" className="warning" onClick={() => void sendCommand("ALL", "logout")}>
            🚪 Log Out All
          </button>
          <button type="button" className="warning" onClick={() => void sendCommand("ALL", "reboot")}>
            🔄 Reboot All
          </button>
          <button type="button" className="danger" onClick={() => void sendCommand("ALL", "shutdown")}>
            ⚡ Shutdown All
          </button>
          <button type="button" className="secondary" onClick={() => void sendCommand("ALL", "block_internet")}>
            🚫 Block Internet All
          </button>
          <button type="button" className="secondary" onClick={() => void sendCommand("ALL", "unblock_internet")}>
            🌐 Unblock Internet All
          </button>
        </div>
        <div className="broadcast-deploy">
          <label style={{ display: "flex", alignItems: "center", gap: "8px" }}>
            <span>Deploy to All PCs:</span>
            <select
              value={broadcastTool}
              onChange={(e) => setBroadcastTool(e.target.value)}
            >
              <option value="">Select tool from catalogue...</option>
              {tools
                .filter((t) => t.activated)
                .map((t) => (
                  <option key={t.id} value={t.install_command}>
                    {t.display_name} ({t.install_command})
                  </option>
                ))}
            </select>
          </label>
          <button
            type="button"
            disabled={!broadcastTool}
            onClick={() => void sendCommand("ALL", "install", broadcastTool)}
          >
            🚀 Push Install Lab-Wide
          </button>
        </div>
      </section>

      {/* User Management & Active Directory */}
      <section className="panel two-column">
        <form onSubmit={createStudent}>
          <p className="eyebrow">ACCOUNT PROVISIONING</p>
          <h2>Create Student Credentials</h2>
          <p className="muted">
            The student ID and password created here authenticate against the Master PC from any lab PC shell.
          </p>
          <label>
            Student ID
            <input
              value={studentId}
              onChange={(e) => setStudentId(e.target.value)}
              placeholder="e.g. 2026-CS-101"
              required
            />
          </label>
          <label>
            Full Name
            <input
              value={studentName}
              onChange={(e) => setStudentName(e.target.value)}
              placeholder="e.g. Jane Doe"
              required
            />
          </label>
          <label>
            Initial Password
            <input
              type="password"
              value={studentPassword}
              onChange={(e) => setStudentPassword(e.target.value)}
              minLength={8}
              required
            />
          </label>
          <button type="submit">+ Create Student Account</button>
        </form>

        <section>
          <p className="eyebrow">ACTIVE DIRECTORY</p>
          <h2>Enrolled Students ({students.length})</h2>
          {students.length === 0 ? (
            <p className="muted">No student accounts found.</p>
          ) : (
            <ul className="student-list">
              {students.map((student) => (
                <li key={student.student_id}>
                  <div className="student-info">
                    <strong>{student.student_id}</strong>
                    <span>{student.full_name}</span>
                  </div>
                  <div className="student-actions">
                    <button
                      type="button"
                      className="secondary small"
                      onClick={() => {
                        setResetTargetId(
                          resetTargetId === student.student_id ? null : student.student_id
                        );
                        setNewStudentPassword("");
                      }}
                    >
                      Reset Password
                    </button>
                    <button
                      type="button"
                      className="danger small"
                      onClick={() => void deleteStudent(student.student_id)}
                    >
                      Delete
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}
          {resetTargetId && (
            <div style={{ marginTop: "12px", padding: "12px", background: "#0f172a", borderRadius: "8px", border: "1px solid #334155" }}>
              <p style={{ fontSize: "12px", marginBottom: "8px" }}>
                Reset password for <strong>{resetTargetId}</strong>:
              </p>
              <div style={{ display: "flex", gap: "8px" }}>
                <input
                  type="password"
                  placeholder="New password (min 8 chars)"
                  value={newStudentPassword}
                  onChange={(e) => setNewStudentPassword(e.target.value)}
                />
                <button
                  type="button"
                  className="small"
                  onClick={() => void submitPasswordReset(resetTargetId)}
                >
                  Save
                </button>
                <button
                  type="button"
                  className="secondary small"
                  onClick={() => setResetTargetId(null)}
                >
                  Cancel
                </button>
              </div>
            </div>
          )}
        </section>

        <section className="panel">
          <div className="panel-heading">
            <div>
              <p className="eyebrow">AUDIT HISTORY</p>
              <h2>Recent workstation events</h2>
            </div>
            <span className="muted">Master timestamps in UTC</span>
          </div>
          {workstationEventsError ? (
            <p className="message" role="alert">{workstationEventsError}</p>
          ) : workstationEvents.length === 0 ? (
            <p className="muted">No workstation events have been recorded.</p>
          ) : (
            <div style={{ maxHeight: "360px", overflowY: "auto" }}>
              {workstationEvents.map((event, index) => (
                <article className="workstation-card" key={`${event.hostname}-${event.occurred_at}-${index}`}>
                  <strong>{event.hostname} · {event.event_type}</strong>
                  <p className="muted">{formatUtc(event.occurred_at)}</p>
                  {event.details != null ? <code>{JSON.stringify(event.details) ?? ""}</code> : null}
                </article>
              ))}
            </div>
          )}
        </section>
      </section>

      {/* Tool Catalogue Management */}
      <section className="panel">
        <p className="eyebrow">TOOL CATALOGUE & TILES</p>
        <h2>Tool & Tile Management</h2>
        <p className="muted">
          Add or remove tools from the master catalogue. Toggling "Activated" governs what tiles students see upon login and allowlists packages for background install.
        </p>

        <div className="two-column" style={{ marginTop: "20px" }}>
          <form onSubmit={createTool}>
            <h3>Add Tool to Catalogue</h3>
            <label>
              Display Name (Tile Label)
              <input
                value={toolName}
                onChange={(e) => setToolName(e.target.value)}
                placeholder="e.g. Visual Studio Code"
                required
              />
            </label>
            <label>
              Launch Command (Local executable)
              <input
                value={toolLaunch}
                onChange={(e) => setToolLaunch(e.target.value)}
                placeholder="e.g. code"
                required
              />
            </label>
            <label>
              Install Command / Winget Package ID
              <input
                value={toolInstall}
                onChange={(e) => setToolInstall(e.target.value)}
                placeholder="e.g. Microsoft.VisualStudioCode"
                required
              />
            </label>
            <button type="submit">+ Add to Catalogue</button>
          </form>

          <div>
            <h3>Available Tools ({tools.length})</h3>
            {tools.length === 0 ? (
              <p className="muted">No tools registered in catalogue.</p>
            ) : (
              <div className="tools-grid" style={{ maxHeight: "360px", overflowY: "auto" }}>
                {tools.map((tool) => (
                  <div className="tool-card" key={tool.id}>
                    <div className="tool-header">
                      <strong>{tool.display_name}</strong>
                      <span className={`badge ${tool.activated ? "active" : "inactive"}`}>
                        {tool.activated ? "Active (Visible)" : "Inactive (Hidden)"}
                      </span>
                    </div>
                    <div className="tool-meta">
                      <span>Launch: <code>{tool.launch_command}</code></span>
                      <span>Package: <code>{tool.install_command}</code></span>
                    </div>
                    <div className="tool-actions">
                      <button
                        type="button"
                        className={tool.activated ? "warning small" : "small"}
                        onClick={() => void toggleTool(tool.id)}
                      >
                        {tool.activated ? "Deactivate" : "Activate"}
                      </button>
                      <button
                        type="button"
                        className="danger small"
                        onClick={() => void deleteTool(tool.id, tool.display_name)}
                      >
                        Remove
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </section>

      {/* Workstation Registration */}
      <section className="panel">
        <form className="provision-form" onSubmit={provisionWorkstation}>
          <div>
            <p className="eyebrow">PROVISIONING</p>
            <h2>Register New Workstation</h2>
            <p className="muted">
              Enter the exact Windows hostname. The secure bundle includes the Master address and a one-click installer. Set the browser download folder to the repository-root "student pc bundles" folder.
            </p>
            {!secureProvisioningEnabled && (
              <p className="message" role="alert">
                Provisioning requires secure mode. Restart the Master with .\scripts\start-secure.ps1, then open this dashboard again. The ZIP downloads to the browser's configured folder.
              </p>
            )}
          </div>
          <label>
            Windows Hostname
            <input
              value={newHostname}
              onChange={(e) => setNewHostname(e.target.value)}
              placeholder="e.g. LAB-PC-01"
              required
            />
          </label>
          <button type="submit" disabled={!secureProvisioningEnabled}>
            Download Setup Bundle (.zip)
          </button>
        </form>
      </section>

      {/* Live Workstations Monitoring */}
      <section className="panel">
        <div className="panel-heading">
          <div>
            <p className="eyebrow">MONITORING & TELEMETRY</p>
            <h2>Connected Workstations ({workstations.length})</h2>
          </div>
          <span className="muted">Updates every 3 seconds</span>
        </div>

        {workstations.length === 0 ? (
          <p className="muted" style={{ marginTop: "16px" }}>
            No lab PCs have registered with the Master PC yet. Provision a workstation above to get started.
          </p>
        ) : (
          <div className="workstation-grid">
            {workstations.map((pc) => {
              const currentToolChoice = selectedTools[pc.hostname] || "";
              return (
                <article className="workstation-card" key={pc.hostname}>
                  <div className="workstation-heading">
                    <h3>{pc.hostname}</h3>
                    <span className={`status ${pc.status}`}>{pc.status}</span>
                  </div>
                  <dl>
                    <dt>Signed-In Student</dt>
                    <dd>
                      {pc.student_id
                        ? `${pc.student_id}${pc.student_name ? ` (${pc.student_name})` : ""}`
                        : "No active session"}
                    </dd>
                    <dt>IP Address</dt>
                    <dd>{pc.ip_address || "Not reported"}</dd>
                    <dt>Operating System</dt>
                    <dd>{pc.operating_system || "Not reported"}</dd>
                    <dt>Shell State</dt>
                    <dd>
                      {pc.shell_state || "Unknown"} · changed {formatUtc(pc.shell_state_changed_at)}
                    </dd>
                    <dt>Active Foreground App</dt>
                    <dd>{pc.active_application || "None"}</dd>
                    <dt>CPU / Memory</dt>
                    <dd>
                      {pc.cpu_percent}% / {pc.memory_percent}%
                    </dd>
                    <dt>Last Heartbeat</dt>
                    <dd>
                      {formatUtc(pc.last_heartbeat_at)}
                    </dd>
                  </dl>

                  <div className="actions">
                    <button
                      type="button"
                      onClick={() => void sendCommand(pc.hostname, "lock")}
                    >
                      Lock
                    </button>
                    <button
                      type="button"
                      className="warning"
                      onClick={() => void sendCommand(pc.hostname, "logout")}
                    >
                      Log Out
                    </button>
                    <button
                      type="button"
                      className="warning"
                      onClick={() => void sendCommand(pc.hostname, "reboot")}
                    >
                      Reboot
                    </button>
                    <button
                      type="button"
                      className="danger"
                      onClick={() => void sendCommand(pc.hostname, "shutdown")}
                    >
                      Shutdown
                    </button>
                    <button
                      type="button"
                      className="danger"
                      disabled={pc.status !== "online"}
                      title={pc.status !== "online" ? "The workstation must be online to receive the revert command." : undefined}
                      onClick={() => void fullRevertWorkstation(pc.hostname)}
                    >
                      Full Revert
                    </button>
                    <button
                      type="button"
                      className="secondary"
                      onClick={() => void sendCommand(pc.hostname, "block_internet")}
                    >
                      Block Net
                    </button>
                    <button
                      type="button"
                      className="secondary"
                      onClick={() => void sendCommand(pc.hostname, "unblock_internet")}
                    >
                      Unblock Net
                    </button>
                  </div>

                  <div className="pc-deploy">
                    <select
                      value={currentToolChoice}
                      onChange={(e) =>
                        setSelectedTools({
                          ...selectedTools,
                          [pc.hostname]: e.target.value,
                        })
                      }
                    >
                      <option value="">Select tool to install...</option>
                      {tools
                        .filter((t) => t.activated)
                        .map((t) => (
                          <option key={t.id} value={t.install_command}>
                            {t.display_name}
                          </option>
                        ))}
                    </select>
                    <button
                      type="button"
                      disabled={!currentToolChoice}
                      onClick={() =>
                        void sendCommand(pc.hostname, "install", currentToolChoice)
                      }
                    >
                      Push
                    </button>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>
    </main>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
