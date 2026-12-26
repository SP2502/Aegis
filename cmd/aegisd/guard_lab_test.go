package main

import (
	"aegis/transport/protocol"
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

type labStep struct {
	operation string
	payload   string
	success   bool
}

func checkLabFlow(t *testing.T, steps []labStep) {
	var input, output bytes.Buffer
	for i, step := range steps {
		if err := protocol.WriteFrame(&input, protocol.Request{
			ProtocolVersion: protocol.Version, RequestID: fmt.Sprint(i + 1),
			Operation: step.operation, Payload: json.RawMessage(step.payload),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := runGuardLab(&input, &output); err != nil {
		t.Fatal(err)
	}
	for i, step := range steps {
		body, err := protocol.ReadFrame(&output)
		if err != nil {
			t.Fatal(err)
		}
		var result protocol.Response
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatal(err)
		}
		if result.Success != step.success || result.RequestID != fmt.Sprint(i+1) {
			t.Fatalf("step %d (%s): expected success=%t, got %+v", i, step.operation, step.success, result.Error)
		}
	}
}

func TestGuardLabSelfAndPartner(t *testing.T) {
	const change = "commitment.requestChange"
	checkLabFlow(t, []labStep{
		{"system.getHealth", `{}`, true},
		{"dns.getStatus", `{}`, true},
		{"network.getStatus", `{}`, true},
		{"network.activate", `{}`, false},
		{change, `{"command":"arm_cooldown","expected_version":1,"hours":2}`, true},
		{change, `{"command":"request","expected_version":2,"action":"SWITCH_TO_PARTNER"}`, true},
		{change, `{"command":"switch_partner","expected_version":3,"secret":"lab example passphrase"}`, false},
		{"lab.advanceCooldown", `{}`, true},
		{change, `{"command":"switch_partner","expected_version":3,"secret":"lab example passphrase"}`, true},
		{change, `{"command":"approve_partner","expected_version":4,"action":"TURN_OFF_GUARD","secret":"lab example passphrase"}`, true},
		{change, `{"command":"turn_off","expected_version":5}`, true},
	})
	checkLabFlow(t, []labStep{
		{change, `{"command":"arm_partner","expected_version":1,"secret":"another test passphrase"}`, true},
		{change, `{"command":"approve_partner","expected_version":2,"action":"DISABLE_ADULT_FILTER","secret":"wrong"}`, false},
		{"protection.setCategoryEnabled", `{"expected_version":3,"category":"adult","enabled":false,"confirm_cooldown":true}`, false},
	})
}
