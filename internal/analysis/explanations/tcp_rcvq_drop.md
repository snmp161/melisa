**TCP Receive Queue Drops**
Packets are being dropped because the receiving application is not reading data fast enough from ESTABLISHED sockets.
**Root Causes:**
- Application blocked on disk I/O, locks, or compute while data arrives
- Single-threaded processing can't keep up with incoming data rate
- GC pauses (Java/Go) stalling the read loop
**Recommendations:**
- Profile the application: is read() blocking on disk, locks, or compute?
- Increase tcp_rmem max for more buffer headroom
- Add more worker threads or use non-blocking I/O