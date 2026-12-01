**TCP Connections Aborted Due to Memory Pressure**
The kernel is killing TCP connections because it ran out of TCP buffer memory.
**Root Causes:**
- tcp_mem limits too low for connection count
- Too many sockets with large receive buffers
- Memory leak in connection handling
**Recommendations:**
- Increase tcp_mem: sysctl -w net.ipv4.tcp_mem='1048576 2097152 4194304'
- Check /proc/net/sockstat for TCP mem usage
- Review application for connection leaks