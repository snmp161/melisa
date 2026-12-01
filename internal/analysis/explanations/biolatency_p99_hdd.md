**High HDD I/O Latency (p99)**
Block I/O p99 latency for rotational disks is elevated.
**Root Causes:**
- Random I/O pattern (seek-heavy)
- Disk approaching capacity (long seek times)
- Head parking or power management
**Recommendations:**
- Check biolatency histogram for bimodal distribution.
- Consider migrating hot data to SSD.
- Review I/O scheduler (deadline/mq-deadline for HDD).