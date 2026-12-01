**Direct Page Reclaim Active**
Applications are blocking while the kernel reclaims memory pages (pgscan_direct).
**Root Causes:**
- Free memory dropped below watermarks, kswapd can't keep up
- vm.min_free_kbytes too low for allocation burst rate
- Large memory consumers exhausting page cache
**Recommendations:**
- Increase vm.watermark_scale_factor to trigger kswapd earlier
- Increase vm.min_free_kbytes to maintain larger free pool
- Check for memory leaks or oversized caches