**Container Memory Near Limit**
Container memory usage is approaching its configured limit. OOM kill risk.
**Root Causes:**
- Memory leak in application
- Memory limit set too tight
- Large in-memory caches or buffers
**Recommendations:**
- Check for memory leaks with 'memleak' (deep profile).
- Review container memory limit configuration.
- Monitor RSS growth over time with 'collect_metrics' diff.