**TCP Zero Window Drops**
The receiver advertised a window of 0 bytes (meaning "stop sending, I'm full"), and the sender dropped packets.
**Root Causes:**
- Application not calling read()/recv() fast enough
- Receive buffer full (tcp_rmem max too small or app holding data)
- Processing bottleneck in the application (CPU, disk, locks)
**Recommendations:**
- Increase tcp_rmem max: sysctl -w net.ipv4.tcp_rmem='4096 131072 16777216'
- Profile application to find the read() bottleneck
- Check ss -tnm for per-socket buffer usage