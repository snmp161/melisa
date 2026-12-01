**CPU PSI Pressure**
Tasks are stalling waiting for CPU time (Pressure Stall Information).
**Root Causes:**
- CPU oversubscription
- Long-running CPU-bound tasks blocking others
- Container CPU quota exhaustion
**Recommendations:**
- Check load average and CPU utilization.
- Run 'collect_metrics' with profile='standard' for runqlat data.
- Review container CPU limits if applicable.