**High SSD I/O Latency (p99)**
Block I/O p99 latency for SSDs exceeds expected range.
**Root Causes:**
- SSD write amplification or garbage collection
- Device queue depth saturation
- Thermal throttling
**Recommendations:**
- Check biolatency histogram for latency distribution.
- Monitor SSD SMART attributes.
- Consider reducing I/O queue depth.