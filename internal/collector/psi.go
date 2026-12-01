package collector

import (
	"path/filepath"

	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

func (c *CPUCollector) parseCPUPSI(data *report.CPUData) error {
	values, err := procfs.ReadPSI(filepath.Join(c.procRoot, "pressure/cpu"))
	data.PSISome10 = values.Some10
	data.PSISome60 = values.Some60
	data.PSIAvailable = new(err == nil)
	return err
}

func (c *DiskCollector) parseIOPSI(data *report.DiskData) error {
	values, err := procfs.ReadPSI(filepath.Join(c.procRoot, "pressure/io"))
	data.PSISome10 = values.Some10
	data.PSISome60 = values.Some60
	data.PSIAvailable = new(err == nil)
	return err
}

func (c *MemoryCollector) parsePSI(data *report.MemoryData) error {
	values, err := procfs.ReadPSI(filepath.Join(c.procRoot, "pressure/memory"))
	data.PSISome10 = values.Some10
	data.PSISome60 = values.Some60
	data.PSIFull10 = values.Full10
	data.PSIFull60 = values.Full60
	data.PSIAvailable = new(err == nil)
	return err
}
