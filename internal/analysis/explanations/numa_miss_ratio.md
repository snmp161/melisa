**NUMA Memory Miss Ratio High**
Processes are accessing memory allocated on a different NUMA node, causing 30-50% latency penalty.
**Root Causes:**
- Process migrated to different NUMA node by scheduler
- Memory allocated before process was pinned to CPU
- sched_numa_balancing disabled or ineffective
**Recommendations:**
- Pin critical processes to NUMA node: numactl --cpunodebind=N --membind=N
- Enable NUMA balancing: sysctl -w kernel.sched_numa_balancing=1
- For databases: use numactl --interleave=all to spread evenly