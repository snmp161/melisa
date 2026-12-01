**High Memory Utilization**
System memory usage exceeds threshold. Risk of OOM kills or swap pressure.
**Root Causes:**
- Memory leak in application
- Misconfigured application heap (JVM, Go GC, etc.)
- Insufficient memory for workload
**Recommendations:**
- Check process RSS in 'collect_metrics' output.
- Run 'memleak' (deep profile) to identify leaking allocations.
- Check for recent OOM kills in dmesg.