**High Average Disk Latency**
Average I/O latency exceeds threshold. Individual requests taking too long.
**Root Causes:**
- Device queue saturation
- Mixed read/write workload causing head seeks (HDD)
- RAID rebuild or filesystem check in background
**Recommendations:**
- Run 'collect_metrics' with focus='disk'.
- Check biolatency histogram for latency distribution shape.