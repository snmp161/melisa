**THP Split Rate High**
Transparent Huge Pages are being split back into small 4KB pages at a high rate.
**Root Causes:**
- Partial page access patterns breaking huge pages
- Memory pressure forcing THP demotion
- Workload pattern incompatible with THP (e.g., fork-heavy, partial mmap)
**Recommendations:**
- Switch THP to madvise: only apps that opt-in get huge pages
- Use madvise(MADV_HUGEPAGE) in application code for specific regions
- THP splits cause TLB invalidation storms — monitor dTLB-load-misses with perf