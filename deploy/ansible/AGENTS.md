# Ansible playbook for a VPS

- Changing a task or a module's arguments: [Ansible builtin collection](https://docs.ansible.com/ansible/latest/collections/ansible/builtin/index.html), search for: `get_url` `checksum`, `unarchive`, `systemd_service`, `argument_specs`
- Changing the service's sandbox or environment: [systemd.exec](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html), search for: `EnvironmentFile`, `AmbientCapabilities`, `ProtectSystem`, `ReadWritePaths`
- Changing how the service starts, stops or restarts: [systemd.service](https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html), search for: `TimeoutStopSec`, `Restart`
