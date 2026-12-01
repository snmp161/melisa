**Listen Queue Overflows**
The TCP accept queue is full — new SYN packets are being dropped.
**Root Causes:**
- nginx/application listen backlog too small (default 511)
- Application not calling accept() fast enough
- Missing SO_REUSEPORT (single accept queue for all workers)
**Recommendations:**
- Add 'reuseport' to nginx listen directive: listen 80 reuseport;
- Increase backlog: listen 80 reuseport backlog=8192;
- Ensure net.core.somaxconn >= backlog value