**Conntrack Table Pressure**
The connection tracking table (nf_conntrack) is approaching capacity.
**Root Causes:**
- Too many concurrent connections for the configured conntrack_max
- Aggressive conntrack timeouts not configured (established default is 5 days)
- DDoS or SYN flood filling the table
**Recommendations:**
- Increase nf_conntrack_max: sysctl -w net.netfilter.nf_conntrack_max=<current*2>
- Reduce conntrack timeouts for faster cleanup
- Consider NOTRACK for traffic that doesn't need stateful tracking