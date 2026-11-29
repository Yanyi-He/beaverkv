package benchmarks

import (
	"testing"

	"github.com/Yanyi-He/beaverkv/api"
	"github.com/Yanyi-He/beaverkv/internal/statemachine"
)

// This measures local state machine throughput, never consensus throughput.
func BenchmarkStateMachinePut(b *testing.B) {
	machine := statemachine.New()
	command := api.Command{Request: api.Request{ClientID: "benchmark"}, Operation: api.Put, Key: "quality", Value: "1080p"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		command.RequestID = uint64(i + 1)
		if _, err := machine.Apply(uint64(i+1), command); err != nil {
			b.Fatal(err)
		}
	}
}
