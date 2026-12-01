**Memory PSI Pressure**
Tasks are stalling due to memory reclaim (page scanning, swap I/O).
**Root Causes:**
- System near OOM boundary
- Heavy page cache thrashing
- Container memory limit too tight
**Recommendations:**
- Check swap usage and available memory.
- Run 'cachestat' to measure page cache hit ratio.
- Check 'oomkill' for recent OOM events.