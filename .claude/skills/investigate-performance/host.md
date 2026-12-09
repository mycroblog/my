# The host: node_exporter by the USE method

For every resource, its **utilization** (how busy), **saturation** (work waiting) and **errors** ([USE method][um]).
The thresholds are the defaults of the alerts of the [node-mixin][mix] unless another source is named; where no source
gives one, the line says so and the trend decides. Over 6 to 24 hours, read each with `range` for the shape and
`max_over_time(<expr>[1h])` for the bursts a 5-minute mean hides ([USE][um]). Drop `{job=~"$job"}`-style matchers
when one node exporter is scraped.

Saturation comes before utilization: latency grows while a resource is still below 100% ([SRE book][sre]), and any
non-zero saturation can matter ([USE][um]). Above 70% utilization, queueing starts to show ([USE][um]).

## CPU

| | Expression | A problem when |
| --- | --- | --- |
| U | `1 - sum(rate(node_cpu_seconds_total{mode=~"idle\|iowait\|steal"}[5m])) / count(node_cpu_seconds_total{mode="idle"})` | above 90% for 15m |
| S | `rate(node_pressure_cpu_waiting_seconds_total[5m])` (PSI some), `rate(node_schedstat_waiting_seconds_total[5m])` | above 0 and growing; no source gives a number |
| S | `node_load1 / on(instance, job) count by (instance, job) (node_cpu_seconds_total{mode="idle"})` | above 2 per core for 15m; load counts tasks waiting on I/O too, so prefer PSI ([Linux checklist][lx]) |
| Steal | `rate(node_cpu_seconds_total{mode="steal"}[5m])` | a noisy neighbour on a VM shows only here; no source gives a number |

`iowait` is idle time while I/O is pending, not CPU work. PSI's `full` for the CPU is not defined for the whole system
([PSI][psi]): ignore `node_pressure_cpu_stalled_seconds_total`.

## Memory

| | Expression | A problem when |
| --- | --- | --- |
| U | `1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes` | above 90% for 15m; MemAvailable, not MemFree, which counts the page cache as used |
| S | `rate(node_pressure_memory_stalled_seconds_total[5m])` (PSI full: every task stalled) | above 0 is thrashing ([PSI][psi]) |
| S | `rate(node_vmstat_pgmajfault[5m])` | above 500/s for 15m |
| E | `increase(node_vmstat_oom_kill[1h])` | above 0 |
| Swap | `node_memory_SwapTotal_bytes` | 0 means a burst ends in the OOM killer (PostgreSQL, Valkey, or my), not in slowness |

## Disk and filesystems

| | Expression | A problem when |
| --- | --- | --- |
| U | `rate(node_disk_io_time_seconds_total[5m])` | above 70%; on SSDs and virtual disks, which serve requests in parallel, 100% need not be saturation (no source confirms how to read it): prefer the next two |
| S | `rate(node_disk_io_time_weighted_seconds_total[5m])` (mean queue depth) | above 10 for 30m |
| S | `rate(node_pressure_io_stalled_seconds_total[5m])` | above 0 and growing |
| Space | `node_filesystem_avail_bytes / node_filesystem_size_bytes` and `predict_linear(node_filesystem_avail_bytes[6h], 24*3600) < 0` | below 40% and full within 24h; below 20% and full within 4h is critical |
| Inodes | `node_filesystem_files_free / node_filesystem_files` | the same as space |

Exclude `fstype=~"tmpfs|ramfs|squashfs"`. Name the filesystem that holds PostgreSQL's data and the logs.

## Network

| | Expression | A problem when |
| --- | --- | --- |
| U | `rate(node_network_{receive,transmit}_bytes_total{device!~"lo\|veth.+"}[5m])` | against the link's or the provider's cap; no source gives a number |
| S | `rate(node_netstat_TcpExt_ListenOverflows[5m])` | above 0: Caddy or my did not accept connections fast enough |
| S | `rate(node_netstat_Tcp_RetransSegs[5m]) / rate(node_netstat_Tcp_OutSegs[5m])`, `rate(node_network_receive_drop_total[5m])` | any is saturation ([Linux checklist][lx]); no ratio is confirmed |
| E | `rate(node_network_receive_errs_total[2m]) / rate(node_network_receive_packets_total[2m])` | above 1% for 1h |

## Kernel limits, services and time

| | Expression | A problem when |
| --- | --- | --- |
| File descriptors | `node_filefd_allocated / node_filefd_maximum` | above 70%, 90% critical; a process's own limit is `process_open_fds / process_max_fds` |
| Conntrack | `node_nf_conntrack_entries / node_nf_conntrack_entries_limit` | above 75% |
| Sockets | `node_sockstat_TCP_inuse`, `node_sockstat_TCP_tw` | no source gives a number: a trend that follows neither the load nor a restart |
| Units | `node_systemd_unit_state{state="failed"} == 1` | any, for 5m |
| Clock | `node_timex_offset_seconds`; `node_timex_sync_status` | beyond ±0.05 s and moving away for 10m; not synchronised for 10m. federation refuses a signature older than `SignatureMaxAge` (`internal/app/federation/signature_policy.go`) |

## Which matter most on one small VM

1. Memory: PSI full, `oom_kill`, MemAvailable, and whether there is swap.
2. CPU: PSI some and schedstat waiting, then steal.
3. Disk: PSI I/O and the queue depth on PostgreSQL's volume, and the filesystems' `predict_linear`.
4. TCP retransmits and listen overflows.
5. Failed units and file descriptors.

A collector that is off by default, such as `processes` or `tcpstat` ([README][rm]), shows as a missing name in
`$O names '^node_<collector>'`: report it as not measured.

[um]: https://www.brendangregg.com/usemethod.html
[lx]: https://www.brendangregg.com/USEmethod/use-linux.html
[sre]: https://sre.google/sre-book/monitoring-distributed-systems/
[mix]: https://github.com/prometheus/node_exporter/tree/master/docs/node-mixin
[rm]: https://github.com/prometheus/node_exporter#collectors
[psi]: https://docs.kernel.org/accounting/psi.html
