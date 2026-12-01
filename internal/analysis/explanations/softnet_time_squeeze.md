**Softnet Time Squeeze**
The kernel NAPI polling budget was exhausted before all packets were processed.
**Root Causes:**
- netdev_budget too low for packet rate (default 300)
- CPU spending too much time in other softirqs
- High PPS on few CPUs without RPS distribution
**Recommendations:**
- Increase net.core.netdev_budget (recommend 600-4096)
- Increase net.core.netdev_budget_usecs (recommend 4000-8000)
- Enable RPS to distribute packet processing across CPUs