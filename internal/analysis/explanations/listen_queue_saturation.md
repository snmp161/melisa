**Listen Queue Saturation**
The TCP accept queue for a listening socket is filling up. When full, new SYN packets are dropped (ListenOverflows).
**Root Causes:**
- Application not calling accept() fast enough (single-threaded accept loop)
- No SO_REUSEPORT: all connections funnel through one accept queue
- Burst of new connections overwhelming the backlog
**Recommendations:**
- Enable SO_REUSEPORT: each worker gets its own accept queue
  - nginx: listen 80 reuseport;
  - Go: set SO_REUSEPORT via ListenConfig.Control
- Increase backlog: net.core.somaxconn=65535
- Add more accept() worker threads