# Windows 11 client

This WPF project is the native student workstation client. It launches as a
normal maximized Windows application and can be closed like other desktop
applications; it is not a kiosk security boundary.

The project consumes the shared protobuf contract from
`..\backend-go\proto\lab\v1\lab.proto`.

`LabAgent` is the privileged Windows Service. It runs as `LocalSystem`, uses a
per-workstation client certificate, maintains the bidirectional heartbeat
stream, and handles approved lock/logout/reboot/shutdown commands. The WPF
shell remains non-privileged.
