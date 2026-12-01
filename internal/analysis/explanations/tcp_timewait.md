**High TIME_WAIT Connections**
Large number of TCP connections in TIME_WAIT state.
**Root Causes:**
- High connection churn (short-lived connections)
- Missing connection pooling / keep-alive
- Ephemeral port exhaustion risk
**Recommendations:**
- Enable connection pooling in application.
- Check net.ipv4.tcp_tw_reuse sysctl setting.
- Consider using persistent connections (HTTP keep-alive).