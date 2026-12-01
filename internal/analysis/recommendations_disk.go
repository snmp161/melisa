package analysis

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
)

func recommendSSDScheduler(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryDisk, func(disk *report.DiskData) {
		for _, dev := range disk.Devices {
			if !dev.Rotational && dev.Scheduler != "" && dev.Scheduler != "mq-deadline" && dev.Scheduler != "none" {
				recs = append(recs, report.Recommendation{
					Category: categoryDisk, Type: recommendationOptimization,
					Title:    fmt.Sprintf("Switch %s to mq-deadline scheduler (SSD)", dev.Name),
					Commands: []string{fmt.Sprintf("echo mq-deadline > /sys/block/%s/queue/scheduler", dev.Name)},
					Persistent: []string{
						fmt.Sprintf("echo 'ACTION==\"add|change\", KERNEL==\"%s\", ATTR{queue/scheduler}=\"mq-deadline\"' >> /etc/udev/rules.d/60-scheduler.rules", dev.Name),
					},
					ExpectedImpact: "Lower latency for SSD workloads",
					Evidence:       formatEvidence("device=%s, scheduler=%s, rotational=false", dev.Name, dev.Scheduler),
					Source:         "Brendan Gregg, Systems Performance ch.9",
				})
			}
		}
	})
	return recs
}

func recommendHDDScheduler(reportData *report.Report) []report.Recommendation {
	var recs []report.Recommendation
	forEachData(reportData, categoryDisk, func(disk *report.DiskData) {
		for _, dev := range disk.Devices {
			if dev.Rotational && dev.Scheduler != "" && dev.Scheduler != "bfq" {
				recs = append(recs, report.Recommendation{
					Category: categoryDisk, Type: recommendationOptimization,
					Title:    fmt.Sprintf("Switch %s to BFQ scheduler (HDD)", dev.Name),
					Commands: []string{fmt.Sprintf("echo bfq > /sys/block/%s/queue/scheduler", dev.Name)},
					Persistent: []string{
						fmt.Sprintf("echo 'ACTION==\"add|change\", KERNEL==\"%s\", ATTR{queue/scheduler}=\"bfq\"' >> /etc/udev/rules.d/60-scheduler.rules", dev.Name),
					},
					ExpectedImpact: "Better I/O fairness for HDD workloads",
					Evidence:       formatEvidence("device=%s, scheduler=%s, rotational=true", dev.Name, dev.Scheduler),
					Source:         "Brendan Gregg, Systems Performance ch.9",
				})
			}
		}
	})
	return recs
}
