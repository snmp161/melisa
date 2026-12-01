**TCP Retransmits**
High TCP retransmission rate indicates packet loss or network congestion.
**Root Causes:**
- Network congestion or packet drops
- Faulty network interface or cable
- TCP buffer overflow (small receive window)
**Recommendations:**
- Run 'collect_metrics' with focus='network' to get tcpretrans events.
- Check for interface errors in network stats.
- Correlate with 'tcpdrop' events if available.