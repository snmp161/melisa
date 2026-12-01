**High Load Average**
The system load (run queue + uninterruptible I/O) exceeds the CPU count.
**Root Causes:**
- CPU saturation (too many runnable tasks)
- High I/O wait (tasks stuck in uninterruptible sleep)
- Fork storms or container CPU throttling
**Recommendations:**
- Check CPU utilization and iowait to distinguish CPU vs I/O saturation.
- Run 'collect_metrics' with profile='standard' to see runqlat distribution.