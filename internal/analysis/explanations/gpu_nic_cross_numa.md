**GPU-NIC Cross-NUMA Topology**
A GPU and NIC are on different NUMA nodes, causing PCIe DMA transfers to cross the interconnect.
**Root Causes:**
- Server hardware design placed GPU and NIC on different CPU sockets
- PCIe slot assignment not optimized for GPU-Direct workloads
**Impact:**
- GPU-Direct RDMA throughput reduced by 30-50%
- Additional latency for every DMA transfer between GPU and NIC
**Recommendations:**
- Move NIC to a PCIe slot on the same NUMA node as the GPU
- If physical move impossible: pin application to the GPU's NUMA node
- Use nvidia-smi topo --matrix to verify topology
- For RDMA: ensure ib_device and GPU share NUMA node