package bisibility

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed schedules_playground_contract.json
var schedulePlaygroundContractJSON []byte

var schedulePlaygroundDefinitions = sync.OnceValue(func() map[string]reportSchema {
	var definitions map[string]reportSchema
	if err := json.Unmarshal(schedulePlaygroundContractJSON, &definitions); err != nil {
		return nil
	}
	return definitions
})

func decodeResponse(raw []byte, contract string, into any) error {
	if contract != "" {
		definitions := schedulePlaygroundDefinitions()
		schema, ok := definitions[contract]
		if !ok || !validReportValue(raw, schema, definitions) {
			return fmt.Errorf("invalid %s response contract", contract)
		}
	}
	return json.Unmarshal(raw, into)
}
