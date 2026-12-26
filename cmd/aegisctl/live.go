package main

import (
	"aegis/core/commitment"
	"aegis/core/safesearch"
	"aegis/transport/client"
	"aegis/transport/protocol"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

func runLive(endpoint string, pid uint32, scope, action string, jsonOutput bool, args []string) error {
	return executeLive(client.Client{Endpoint: endpoint, ExpectedPID: pid}, scope, action, jsonOutput, args)
}

type caller interface {
	Call(context.Context, string, any) (protocol.Response, error)
}

func executeLive(c caller, scope, action string, jsonOutput bool, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("live command required")
	}
	op := ""
	payload := map[string]any{}
	switch args[0] {
	case "status":
		op = "protection.getStatus"
	case "resources":
		op = "system.getResources"
	case "health":
		op = "system.getHealth"
	case "capabilities":
		op = "system.getCapabilities"
	case "commitment":
		var target commitment.Action
		if len(args) == 3 {
			switch args[2] {
			case "disable-adult":
				target = commitment.DisableAdultFilter
			case "disable-safesearch":
				target = commitment.DisableSafeSearch
			case "uninstall":
				target = commitment.Uninstall
			case "switch-to-cooldown":
				target = commitment.SwitchToCooldown
			case "switch-to-partner":
				target = commitment.SwitchToPartner
			case "turn-off-guard":
				target = commitment.TurnOffGuard
			}
		}
		switch {
		case len(args) == 2 && args[1] == "status":
			op = "commitment.getStatus"
		case len(args) == 2 && (args[1] == "arm-partner" || args[1] == "switch-partner"):
			secret, err := readPartnerSecret(true)
			if err != nil {
				return err
			}
			op = "commitment.requestChange"
			payload["command"] = strings.ReplaceAll(args[1], "-", "_")
			payload["secret"] = secret
		case len(args) == 3 && args[1] == "approve" && target != "":
			secret, err := readPartnerSecret(false)
			if err != nil {
				return err
			}
			op = "commitment.requestChange"
			payload["command"] = "approve_partner"
			payload["secret"] = secret
			payload["action"] = target
		case len(args) == 3 && (args[1] == "arm-cooldown" || args[1] == "switch-cooldown"):
			hours, err := strconv.Atoi(args[2])
			if err != nil {
				return fmt.Errorf("cooldown duration must be an integer number of hours")
			}
			op = "commitment.requestChange"
			payload["command"] = strings.ReplaceAll(args[1], "-", "_")
			payload["hours"] = hours
		case len(args) == 3 && args[1] == "request" && target != "":
			op = "commitment.requestChange"
			payload["command"] = "request"
			payload["action"] = target
		case len(args) == 2 && args[1] == "cancel":
			op = "commitment.requestChange"
			payload["command"] = "cancel"
		case len(args) == 2 && args[1] == "recover":
			op = "commitment.requestChange"
			payload["command"] = "partner_recovery"
		case len(args) == 2 && args[1] == "turn-off":
			op = "commitment.requestChange"
			payload["command"] = "turn_off"
		default:
			return fmt.Errorf("commitment status | arm-cooldown HOURS | arm-partner | request ACTION | approve ACTION | switch-cooldown HOURS | switch-partner | recover | turn-off | cancel required")
		}
	case "modules":
		if len(args) != 2 || args[1] != "list" {
			return fmt.Errorf("modules list required")
		}
		op = "protection.getModules"
	case "rules":
		if len(args) < 2 {
			return fmt.Errorf("rules operation required")
		}
		switch args[1] {
		case "list":
			op = "rules.list"
		case "test":
			if len(args) != 3 {
				return fmt.Errorf("domain required")
			}
			op = "rules.test"
			payload["domain"] = args[2]
		case "add", "remove":
			if len(args) != 3 {
				return fmt.Errorf("domain required")
			}
			op = "rules.add"
			if args[1] == "remove" {
				op = "rules.delete"
			}
			payload["domain"] = args[2]
			if op == "rules.add" {
				payload["match_scope"] = scope
				payload["action"] = action
				payload["category"] = "custom"
			}
		default:
			return fmt.Errorf("unsupported rule command")
		}
	case "dns":
		if len(args) != 2 || args[1] != "status" {
			return fmt.Errorf("dns status required")
		}
		op = "dns.getStatus"
	case "safesearch":
		if len(args) < 2 {
			return fmt.Errorf("safesearch status|providers|verify|enable PROVIDER...|restore|disable required")
		}
		switch args[1] {
		case "status":
			op = "safesearch.getStatus"
		case "providers":
			op = "safesearch.getProviders"
		case "verify":
			op = "safesearch.verify"
		case "enable":
			if len(args) < 3 {
				return fmt.Errorf("provider required")
			}
			op = "safesearch.configure"
			payload["enabled"] = true
			payload["providers"] = args[2:]
		case "restore":
			op = "safesearch.configure"
			payload["enabled"] = true
		case "disable":
			op = "safesearch.configure"
			payload["enabled"] = false
			payload["providers"] = []string{}
			if len(args) == 3 && args[2] == "--confirm-approval" {
				payload["confirm_approval"] = true
			}
		default:
			return fmt.Errorf("unsupported SafeSearch command")
		}
		if args[1] != "enable" && len(args) != 2 && payload["confirm_approval"] != true {
			return fmt.Errorf("unexpected arguments")
		}

	case "intelligence":
		if len(args) < 2 {
			return fmt.Errorf("intelligence command required")
		}
		switch args[1] {
		case "status":
			op = "intelligence.getStatus"
		case "info":
			op = "intelligence.getDatasetInfo"
		case "update":
			op = "intelligence.update"
		case "categories":
			op = "intelligence.getCategories"
		case "lookup":
			if len(args) != 3 {
				return fmt.Errorf("domain required")
			}
			op = "intelligence.lookupDomain"
			payload["domain"] = args[2]
		default:
			return fmt.Errorf("unknown intelligence command")
		}
		if args[1] != "lookup" && len(args) != 2 {
			return fmt.Errorf("unexpected arguments")
		}
	case "protection":
		if len(args) == 2 && args[1] == "categories" {
			op = "protection.getCategories"
		} else if len(args) == 4 && args[1] == "disable" && args[2] == "adult" &&
			(args[3] == "--confirm-cooldown" || args[3] == "--confirm-approval") {
			op = "protection.setCategoryEnabled"
			payload["category"] = "adult"
			payload["enabled"] = false
			payload["confirm_cooldown"] = true
		} else if len(args) == 3 && (args[1] == "enable" || args[1] == "disable") {
			op = "protection.setCategoryEnabled"
			payload["category"] = args[2]
			payload["enabled"] = args[1] == "enable"
		} else {
			return fmt.Errorf("protection categories|enable|disable CATEGORY required")
		}

	case "network":
		if len(args) < 2 {
			return fmt.Errorf("network command required")
		}
		switch args[1] {
		case "status":
			op = "network.getStatus"
		case "check":
			op = "network.checkCompatibility"
		case "adapters":
			op = "network.getAdapters"
		case "verify":
			op = "network.verify"
		case "activate", "deactivate", "recover":
			resume := args[1] == "activate" && len(args) == 4 && args[2] == "--resume-on-restart" && args[3] == "--consent"
			if !resume && (len(args) != 3 || args[2] != "--consent") {
				return fmt.Errorf("explicit --yes is required before network commands")
			}
			payload["consent"] = true
			if resume {
				payload["resume_on_restart"] = true
			}
			switch args[1] {
			case "activate":
				op = "network.activate"
			case "deactivate":
				op = "network.deactivate"
			case "recover":
				op = "network.recover"
			}
		default:
			return fmt.Errorf("unsupported network command")
		}
		if len(args) != 2 && op != "network.activate" && op != "network.deactivate" && op != "network.recover" {
			return fmt.Errorf("unexpected arguments")
		}
	case "config":
		if len(args) != 2 || args[1] != "validate" {
			return fmt.Errorf("config validate required")
		}
		op = "config.validate"
	default:
		return fmt.Errorf("unsupported live command")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if op == "rules.add" || op == "rules.delete" || op == "protection.setCategoryEnabled" || op == "safesearch.configure" || op == "commitment.requestChange" {
		response, e := c.Call(ctx, "config.get", map[string]any{})
		if e != nil {
			if jsonOutput {
				json.NewEncoder(outputWriter()).Encode(response)
			}
			return e
		}
		b, e := json.Marshal(response.Result)
		if e != nil {
			return e
		}
		var v struct {
			PolicyVersion uint64 `json:"policy_version"`
			SafeSearch    struct {
				Providers []string `json:"providers"`
			} `json:"safesearch"`
		}
		if e = json.Unmarshal(b, &v); e != nil {
			return e
		}
		payload["expected_version"] = v.PolicyVersion
		if args[0] == "safesearch" && args[1] == "restore" {
			providers := v.SafeSearch.Providers
			if len(providers) == 0 {
				providers = safesearch.SearchEngines()
			}
			payload["providers"] = providers
		}
	}
	if op == "network.activate" {
		prepared, e := c.Call(ctx, "network.prepareActivation", map[string]any{})
		if e != nil {
			return e
		}
		b, _ := json.Marshal(prepared.Result)
		var plan struct {
			TransactionID string `json:"transaction_id"`
		}
		if json.Unmarshal(b, &plan) != nil || plan.TransactionID == "" {
			return fmt.Errorf("invalid prepared transaction")
		}
		payload["transaction_id"] = plan.TransactionID
	}
	response, e := c.Call(ctx, op, payload)
	if jsonOutput {
		json.NewEncoder(outputWriter()).Encode(response)
	} else if e == nil {
		b, _ := json.MarshalIndent(response.Result, "", "  ")
		fmt.Println(string(b))
	}
	return e
}

func readPartnerSecret(confirm bool) (string, error) {
	info, err := os.Stdin.Stat()
	if err == nil && info.Mode()&os.ModeCharDevice != 0 {
		return readPartnerConsole(confirm)
	}
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return "", fmt.Errorf("supply the partner passphrase on a private stdin pipe")
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 131))
	if err != nil || len(raw) > 130 {
		return "", fmt.Errorf("invalid partner passphrase input")
	}
	defer clear(raw)
	return validatePartnerInput(raw)
}

func validatePartnerInput(raw []byte) (string, error) {
	secret := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if len(secret) == 0 || len(secret) > 128 || strings.ContainsAny(secret, "\r\n\x00") {
		return "", fmt.Errorf("invalid partner passphrase input")
	}
	return secret, nil
}
