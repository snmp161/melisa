package report

import (
	"encoding/json"
	"fmt"
	"strings"
)

// UnmarshalJSON decodes collector payloads into their concrete model types.
func (r *Result) UnmarshalJSON(data []byte) error {
	type resultAlias Result
	var decoded struct {
		resultAlias
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	*r = Result(decoded.resultAlias)
	r.Data = nil
	if len(decoded.Data) == 0 || strings.TrimSpace(string(decoded.Data)) == "null" {
		return nil
	}

	payload, err := decodeCollectorData(r.Collector, decoded.Data)
	if err != nil {
		return fmt.Errorf("decode %s data: %w", r.Collector, err)
	}
	r.Data = payload
	return nil
}

func decodeCollectorData(collector string, raw json.RawMessage) (any, error) {
	var destination any
	switch collector {
	case "cpu_utilization":
		destination = &CPUData{}
	case "memory_info":
		destination = &MemoryData{}
	case "disk_stats":
		destination = &DiskData{}
	case "network_stats":
		destination = &NetworkData{}
	case "process_info":
		destination = &ProcessData{}
	case "container_info":
		destination = &ContainerData{}
	case "system_info":
		destination = &SystemInfo{}
	case "gpu_pcie":
		destination = &PCIeTopology{}
	case "profile", "offcputime":
		destination = &StackData{}
	default:
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			return nil, err
		}
		return generic, nil
	}
	if err := json.Unmarshal(raw, destination); err != nil {
		return nil, err
	}
	return destination, nil
}
