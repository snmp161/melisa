**UDP Receive Buffer Overflow**
The kernel is dropping UDP packets because the socket receive buffer is full.
**Root Causes:**
- Application not reading from socket fast enough
- net.core.rmem_max too low (default 212992 bytes)
- Application SO_RCVBUF not large enough
- Bursty traffic overwhelming buffer (common in DNS, statsd, syslog)
**Recommendations:**
- Increase rmem_max: sysctl -w net.core.rmem_max=26214400
- Application should set SO_RCVBUF to larger value
- Consider multiple listener threads or SO_REUSEPORT