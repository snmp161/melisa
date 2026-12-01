// GPU and PCIe topology collector (Tier 1).
// Detects NVIDIA GPUs via nvidia-smi, maps PCI devices to NUMA nodes,
// flags GPU-NIC pairs on different NUMA nodes.
package collector

import (
	"context"
	"errors"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// GPUCollector detects GPUs and PCIe topology.
type GPUCollector struct {
	sysRoot string
	cmdRun  CommandRunner
}

func NewGPUCollector(sysRoot string) *GPUCollector {
	return &GPUCollector{sysRoot: sysRoot, cmdRun: &ExecCommandRunner{}}
}

func (*GPUCollector) Name() string              { return string(report.CollectorGPUPCIe) }
func (*GPUCollector) Category() report.Category { return report.CategorySystem }
func (c *GPUCollector) Available() Availability {
	return Availability{Tier: 1}
}

func (c *GPUCollector) Collect(ctx context.Context, _ CollectConfig) (*report.Result, error) {
	start := time.Now()
	topo := &report.PCIeTopology{
		NICNUMAMap: make(map[string]int),
	}

	var resultErrors []string

	// Detect NVIDIA GPUs via nvidia-smi
	gpus, err := c.detectNvidiaGPUs(ctx)
	if err != nil {
		resultErrors = append(resultErrors, err.Error())
	}
	topo.GPUs = gpus

	// Build NIC → NUMA node map from sysfs
	c.buildNICNUMAMap(topo)

	// Find GPU-NIC cross-NUMA pairs
	c.findCrossNUMAPairs(topo)

	// An empty topology is a result too: no NVIDIA GPU and no NIC with
	// NUMA affinity was found.
	return &report.Result{
		Collector: c.Name(),
		Category:  c.Category(),
		Tier:      1,
		StartTime: start,
		EndTime:   time.Now(),
		Data:      topo,
		Errors:    resultErrors,
	}, nil
}

// detectNvidiaGPUs queries nvidia-smi for GPU information. A missing
// nvidia-smi means there is no NVIDIA GPU to query and is not an error; a
// failing or hanging nvidia-smi is, since it often points to a driver problem.
func (c *GPUCollector) detectNvidiaGPUs(ctx context.Context) ([]report.GPUDevice, error) {
	// Dedicated 5s timeout — nvidia-smi can hang on driver issues
	nvsmiCtx, nvsmiCancel := context.WithTimeout(ctx, 5*time.Second)
	defer nvsmiCancel()
	out, err := c.cmdRun.Run(nvsmiCtx, "nvidia-smi",
		"--query-gpu=index,name,driver_version,pci.bus_id,memory.total,memory.used,utilization.gpu,utilization.memory,temperature.gpu,power.draw",
		"--format=csv,noheader,nounits")
	if errors.Is(err, exec.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi: %w", err)
	}

	var gpus []report.GPUDevice
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Split(line, ", ")
		if len(fields) < 4 {
			continue
		}
		idx, _ := strconv.Atoi(strings.TrimSpace(fields[0]))
		gpu := report.GPUDevice{
			Index:  idx,
			Name:   strings.TrimSpace(fields[1]),
			Driver: strings.TrimSpace(fields[2]),
			PCIBus: strings.TrimSpace(fields[3]),
		}
		if len(fields) > 4 {
			gpu.MemoryTotal, _ = strconv.ParseInt(strings.TrimSpace(fields[4]), 10, 64)
		}
		if len(fields) > 5 {
			gpu.MemoryUsed, _ = strconv.ParseInt(strings.TrimSpace(fields[5]), 10, 64)
		}
		if len(fields) > 6 {
			gpu.UtilGPU, _ = strconv.Atoi(strings.TrimSpace(fields[6]))
		}
		if len(fields) > 7 {
			gpu.UtilMemory, _ = strconv.Atoi(strings.TrimSpace(fields[7]))
		}
		if len(fields) > 8 {
			gpu.Temperature, _ = strconv.Atoi(strings.TrimSpace(fields[8]))
		}
		if len(fields) > 9 {
			if pw, ok := finiteFloat(strings.TrimSpace(fields[9])); ok {
				gpu.PowerWatts = int(pw)
			}
		}

		// Get NUMA node from sysfs
		gpu.NUMANode = c.pciNUMANode(gpu.PCIBus)

		gpus = append(gpus, gpu)
	}
	return gpus, nil
}

// buildNICNUMAMap maps each physical NIC to its NUMA node.
func (c *GPUCollector) buildNICNUMAMap(topo *report.PCIeTopology) {
	netDir := filepath.Join(c.sysRoot, "class", "net")
	entries, err := os.ReadDir(netDir)
	if err != nil {
		return
	}

	for _, e := range entries {
		name := e.Name()
		if name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") {
			continue
		}
		numaFile := filepath.Join(netDir, name, "device", "numa_node")
		if data, err := os.ReadFile(numaFile); err == nil {
			node, _ := strconv.Atoi(strings.TrimSpace(string(data)))
			if node >= 0 {
				topo.NICNUMAMap[name] = node
			}
		}
	}
}

// findCrossNUMAPairs identifies GPU-NIC pairs on different NUMA nodes.
func (*GPUCollector) findCrossNUMAPairs(topo *report.PCIeTopology) {
	for _, gpu := range topo.GPUs {
		for nic, nicNode := range topo.NICNUMAMap {
			if gpu.NUMANode != nicNode && gpu.NUMANode >= 0 && nicNode >= 0 {
				topo.CrossNUMAPairs = append(topo.CrossNUMAPairs, report.CrossNUMAPair{
					GPU:     gpu.Name,
					GPUNode: gpu.NUMANode,
					NIC:     nic,
					NICNode: nicNode,
				})
			}
		}
	}
}

// pciNUMANode reads the NUMA node for a PCI device from sysfs.
// PCIBus format from nvidia-smi: "00000000:01:00.0"
func (c *GPUCollector) pciNUMANode(pciBus string) int {
	// Try direct sysfs path
	numaFile := filepath.Join(c.sysRoot, "bus", "pci", "devices", pciBus, "numa_node")
	if data, err := os.ReadFile(numaFile); err == nil {
		node, _ := strconv.Atoi(strings.TrimSpace(string(data)))
		return node
	}
	return -1
}
