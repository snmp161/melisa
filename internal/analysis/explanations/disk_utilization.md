**High Disk Utilization**
Disk bandwidth or IOPS capacity is near saturation.
**Root Causes:**
- Write-heavy workload (logging, database WAL)
- Large sequential reads (backup, scan)
- Too many random IOPS for device capacity
**Recommendations:**
- Run 'collect_metrics' with focus='disk' for biolatency/biotop data.
- Identify top I/O consumers with 'biotop'.
- Consider I/O scheduling changes or faster storage.