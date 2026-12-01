**High Disk Latency**
Disk I/O completion time is high (>50ms avg). Use 'collect_metrics' with focus='disk'.
**Root Causes:**
- Saturated disk bandwidth or IOPS.
- Random I/O pattern on rotational HDD.
- fsync() storms (e.g., Kafka, database commit logs).
**Recommendations:**
- Check 'biolatency' for distribution (bimodal? long tail?).
- Check 'biotop' or 'ext4slower' to identify the process.