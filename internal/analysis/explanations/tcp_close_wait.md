**CLOSE_WAIT Socket Accumulation**
Sockets stuck in CLOSE_WAIT state — the remote peer closed the connection but the application never called close().
**Root Causes:**
- Application bug: not closing sockets after use (missing defer conn.Close())
- Connection pool leak: borrowed connections never returned
- Blocked application thread: close() never reached due to deadlock or exception
**Recommendations:**
- Identify the leaking process: ss -tnp state close-wait
- Review application code for missing socket close() calls
- Add connection pool timeouts and leak detection