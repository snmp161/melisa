**Swap Usage**
System is using swap space, indicating memory pressure.
**Root Causes:**
- Physical memory exhausted
- Memory leak causing gradual swap-in
- Overcommitted memory (vm.overcommit)
**Recommendations:**
- Check 'memory_utilization' anomaly for context.
- Identify top RSS consumers in process list.
- Consider increasing RAM or reducing workload memory footprint.