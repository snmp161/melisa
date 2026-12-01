**High CPU I/O Wait**
CPUs are spending significant time blocked on I/O operations.
**Root Causes:**
- Slow disk I/O (saturated disk, rotational HDD with random access)
- NFS or network filesystem latency
- Synchronous I/O in application hot path
**Recommendations:**
- Run 'collect_metrics' with focus='disk' to identify slow devices.
- Check 'biolatency' and 'biotop' for I/O latency breakdown.