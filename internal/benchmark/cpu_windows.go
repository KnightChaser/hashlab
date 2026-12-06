package benchmark

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// cpuName reads the processor name string from the registry (no elevation).
func cpuName() (string, string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return "unavailable", "registry not readable"
	}
	defer k.Close()
	s, _, err := k.GetStringValue("ProcessorNameString")
	if err != nil || strings.TrimSpace(s) == "" {
		return "unavailable", "registry value missing"
	}
	return strings.TrimSpace(s), "registry ProcessorNameString"
}
