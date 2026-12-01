**I/O PSI Pressure**
Tasks are stalling waiting for I/O operations to complete.
**Root Causes:**
- Slow disk or filesystem
- Heavy synchronous I/O workload
- Network filesystem (NFS) latency
**Recommendations:**
- Check disk utilization and latency.
- Run 'collect_metrics' with focus='disk'.
- Consider async I/O or faster storage.