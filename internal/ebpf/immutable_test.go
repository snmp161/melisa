package ebpf

import "testing"

func TestNativeProgramsReturnsIndependentSpecifications(t *testing.T) {
	first := NativePrograms()
	first[0].Name = "mutated"
	first[0].MapNames[0] = "mutated"
	second := NativePrograms()
	if second[0].Name != "tcpretrans" || second[0].MapNames[0] != "events" {
		t.Fatalf("native program specification was mutated: %+v", second[0])
	}
}
