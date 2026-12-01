**Container CPU Throttling**
Container is hitting its CPU quota limit, causing forced throttling.
**Root Causes:**
- CPU limit set too low for workload
- Bursty CPU usage pattern
- Noisy neighbor in shared host
**Recommendations:**
- Increase container CPU limit or request.
- Profile application to reduce CPU usage.
- Check runqlat to measure the throttling impact on latency.