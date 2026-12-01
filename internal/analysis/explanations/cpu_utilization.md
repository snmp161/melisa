**High CPU Utilization**
CPU utilization exceeds threshold. Tasks may experience scheduling delays.
**Root Causes:**
- Compute-intensive workload (compilation, encoding, ML training)
- Runaway process or infinite loop
- Insufficient CPU resources for workload
**Recommendations:**
- Run 'collect_metrics' with profile='standard' to get stack traces and run queue latency.
- Check 'runqlat' histogram for scheduling delay distribution.
- Use focus='stacks' to identify hot functions.