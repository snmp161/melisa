package collector

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

func (c *NetworkCollector) parseSoftnetStat() ([]report.SoftnetStats, sourceErrors) {
	path := filepath.Join(c.procRoot, "net", "softnet_stat")
	file, err := os.Open(path)
	if err != nil {
		return nil, sourceErrors{procfs.NewSourceError(path, err).Error()}
	}
	defer func() { _ = file.Close() }()

	var resultErrors sourceErrors
	var stats []report.SoftnetStats
	scanner := bufio.NewScanner(file)
	line := 0
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		cpu := line
		switch {
		case len(fields) >= 15:
			parsed, err := strconv.ParseInt(fields[12], 16, 32)
			if err == nil && parsed < 0 {
				err = errors.New("negative CPU ID")
			}
			if err != nil {
				resultErrors.add(procfs.NewMalformedError(path, err))
				line++
				continue
			}
			cpu = int(parsed)
		default:
			if line == 0 {
				online, err := c.allCPUsOnline()
				if err != nil {
					return nil, sourceErrors{err.Error()}
				}
				if !online {
					return nil, sourceErrors{procfs.NewMalformedError(path, errors.New("softnet_stat has no CPU column and not all CPUs are online")).Error()}
				}
			}
		}
		processed, _ := strconv.ParseInt(fields[0], 16, 64)
		dropped, _ := strconv.ParseInt(fields[1], 16, 64)
		timeSqueeze, _ := strconv.ParseInt(fields[2], 16, 64)
		stats = append(stats, report.SoftnetStats{CPU: cpu, Processed: processed, Dropped: dropped, TimeSqueeze: timeSqueeze})
		line++
	}
	if err := scanner.Err(); err != nil {
		resultErrors.add(procfs.NewMalformedError(path, err))
	}
	return stats, resultErrors
}

func (c *NetworkCollector) allCPUsOnline() (bool, error) {
	possiblePath := filepath.Join(c.sysRoot, "devices", "system", "cpu", "possible")
	possible, err := os.ReadFile(possiblePath)
	if err != nil {
		return false, procfs.NewSourceError(possiblePath, err)
	}
	onlinePath := filepath.Join(c.sysRoot, "devices", "system", "cpu", "online")
	online, err := os.ReadFile(onlinePath)
	if err != nil {
		return false, procfs.NewSourceError(onlinePath, err)
	}
	return strings.TrimSpace(string(possible)) == strings.TrimSpace(string(online)), nil
}
