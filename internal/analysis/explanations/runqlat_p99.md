**High Run Queue Latency**
Tasks are waiting in the CPU run queue (scheduler delay) for extended periods.
**Root Causes:**
- CPU saturation (more runnable tasks than CPUs)
- Priority inversion or RT scheduling issues
- Container CPU throttling
**Recommendations:**
- Check CPU utilization and load average.
- Use focus='stacks' to see what's consuming CPU.
- Consider increasing CPUs or reducing parallelism.