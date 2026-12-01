**Memory Saturation**
System is running out of RAM, inducing swapping or OOM kills.
**Root Causes:**
- Memory leak in application.
- Missized JVM heap or container limits.
**Recommendations:**
- Check 'oomkill' for recent kills.
- Run 'memleak' (deep profile) to find leaking stacks.