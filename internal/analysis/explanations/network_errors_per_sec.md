**Network Interface Errors**
Network interface is reporting errors (CRC, frame, carrier errors).
**Root Causes:**
- Faulty cable or connector
- NIC hardware issue
- Driver bug or MTU mismatch
**Recommendations:**
- Check interface error counters in 'collect_metrics' network data.
- Try replacing cable or switching ports.
- Check dmesg for NIC error messages.