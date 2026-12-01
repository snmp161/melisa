**Memory Compaction Stalls**
Memory allocation is blocking while the kernel compacts (defragments) memory.
**Root Causes:**
- Memory fragmented — no contiguous pages for higher-order allocations
- THP (Transparent Huge Pages) requesting 2MB contiguous blocks
- Long-running system without periodic defragmentation
**Recommendations:**
- Switch THP to madvise mode: echo madvise > /sys/kernel/mm/transparent_hugepage/enabled
- Set THP defrag to defer+madvise: echo defer+madvise > /sys/kernel/mm/transparent_hugepage/defrag
- Trigger manual compaction: echo 1 > /proc/sys/vm/compact_memory