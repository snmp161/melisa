**High DNS Latency**
DNS lookups are taking unusually long, adding latency to network operations.
**Root Causes:**
- Slow or unreachable DNS server
- DNS cache misses (TTL expired, new domains)
- Network issues between host and DNS server
**Recommendations:**
- Check /etc/resolv.conf for DNS server configuration.
- Run 'gethostlatency' to see per-lookup latency.
- Consider local DNS caching (systemd-resolved, dnsmasq).