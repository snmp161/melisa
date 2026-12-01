**CPU Saturation**
The CPU is fully utilized (0% idle) and tasks are waiting in the run queue (high load average).
**Root Causes:**
- Infinite loop in application
- Crypto mining or compute-intensive task
- Container CPU quota throttling (if in container)
**Recommendations:**
- Run 'collect_metrics' with focus='stacks' (profile=standard) to see what functions are consuming CPU.
- Check 'runqlat' histogram for scheduling latency.