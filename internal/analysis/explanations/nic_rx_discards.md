**NIC Ring Buffer Overflow (rx_discards)**
The NIC is dropping packets at hardware level because the receive ring buffer is full.
**Root Causes:**
- Ring buffer too small for traffic burst rate
- CPU not processing packets fast enough (softirq bottleneck)
- No RPS/RSS distributing packets across CPUs
**Recommendations:**
- Increase ring buffer: ethtool -G <iface> rx <max>
- Increase netdev_budget for faster softirq processing
- Enable RPS or pin IRQ affinity for even distribution