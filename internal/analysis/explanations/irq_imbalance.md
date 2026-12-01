**Network IRQ Imbalance**
Network interrupts (NET_RX) are heavily concentrated on one or few CPUs.
**Root Causes:**
- NIC has single RX queue (or RSS not configured)
- IRQ affinity pinned to single CPU
- RPS (Receive Packet Steering) not enabled
**Recommendations:**
- Enable RPS: echo <cpu_mask> > /sys/class/net/<dev>/queues/rx-*/rps_cpus
- Configure IRQ affinity: spread interrupts across CPUs (irqbalance)
- Check if NIC supports multi-queue RSS (ethtool -l)