**Softnet Packet Drops**
The kernel is dropping packets because softirq processing can't keep up with NIC ingress rate.
**Root Causes:**
- NIC PPS exceeds single CPU processing capacity without RPS
- netdev_budget too low for traffic volume
- IRQ affinity misconfigured (all interrupts on one CPU)
**Recommendations:**
- Enable RPS to distribute packet processing across CPUs
- Increase net.core.netdev_budget (default 300, recommend 4096)
- Pin IRQ affinity 1:1 (queue N → CPU N)