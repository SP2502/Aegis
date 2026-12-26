package main

import (
	"aegis-intelligence/pkg/dataset"
	"aegis-intelligence/pkg/domain"
	"aegis-intelligence/pkg/release"
	"aegis-intelligence/pkg/updater"
	"aegis/internal/config"
	"aegis/internal/intelligence"
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flag := flag.NewFlagSet("aegis-import", flag.ContinueOnError)
	replace := flag.Bool("replace", false, "Replace a blocklist from another source (this stops its updates)")
	inputPath := flag.String("input", "", "Path to text file containing domains (one per line, hosts format, or CSV)")
	category := flag.String("category", "adult", "Category: adult, gambling, malware, or phishing")
	scope := flag.String("scope", "subdomains", "Match scope: subdomains or exact")
	configPath := flag.String("config", "", "Path to AEGIS config.json")
	repoName := flag.String("repo", "local/database", "Repository identifier for manifest trust")
	keyPath := flag.String("key", "", "Path to persistent Ed25519 private key (auto-generated if empty)")
	if err := flag.Parse(args); err != nil {
		return err
	}

	if *inputPath == "" {
		return fmt.Errorf("missing -input path. Usage: aegis-import -input <domains.txt> [-category adult]")
	}

	// Resolve config path
	if *configPath == "" {
		programData := os.Getenv("ProgramData")
		if programData != "" {
			*configPath = filepath.Join(programData, "AEGIS", "config.json")
		} else {
			*configPath = "state/config.json"
		}
	}

	// Determine category bit
	var mask uint16
	switch strings.ToLower(*category) {
	case "adult":
		mask = 1
	case "gambling":
		mask = 2
	case "malware":
		mask = 4
	case "phishing":
		mask = 8
	default:
		return fmt.Errorf("unknown category %q (supported: adult, gambling, malware, phishing)", *category)
	}

	matchSubdomains := strings.ToLower(*scope) != "exact"

	fmt.Printf("[1/5] Reading and normalizing domains from %s...\n", *inputPath)
	file, err := os.Open(*inputPath)
	if err != nil {
		return fmt.Errorf("failed to open input file: %w", err)
	}
	defer file.Close()

	entriesMap := make(map[string]dataset.Entry)
	scanner := bufio.NewScanner(file)
	// Allow large lines
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	lineNum := 0
	loaded := 0
	rejected := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}

		// Handle hosts file format (e.g. "0.0.0.0 example.com" or "127.0.0.1 example.com")
		fields := strings.Fields(line)
		hostCandidate := fields[0]
		if len(fields) >= 2 && (fields[0] == "0.0.0.0" || fields[0] == "127.0.0.1" || strings.Contains(fields[0], ":")) {
			hostCandidate = fields[1]
		} else if strings.Contains(line, ",") {
			// Handle CSV format (take first column)
			parts := strings.Split(line, ",")
			hostCandidate = strings.TrimSpace(parts[0])
		}

		// Strip scheme or paths if user pasted URLs
		if idx := strings.Index(hostCandidate, "://"); idx != -1 {
			hostCandidate = hostCandidate[idx+3:]
		}
		if idx := strings.IndexAny(hostCandidate, "/?#"); idx != -1 {
			hostCandidate = hostCandidate[:idx]
		}
		if idx := strings.Index(hostCandidate, ":"); idx != -1 {
			hostCandidate = hostCandidate[:idx]
		}
		hostCandidate = strings.TrimSpace(hostCandidate)

		// Normalize using AEGIS domain rules
		norm, err := domain.Normalize(hostCandidate)
		if err != nil || norm.Kind != domain.Name || norm.Value == "" {
			rejected++
			continue
		}

		dataset.Merge(entriesMap, norm.Value, mask, matchSubdomains)
		loaded++
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading file: %w", err)
	}

	uniqueCount := len(entriesMap)
	fmt.Printf("      Loaded %d entries, %d unique valid domains, %d invalid/skipped.\n", loaded, uniqueCount, rejected)
	if uniqueCount == 0 {
		return fmt.Errorf("no valid domains found in input")
	}

	fmt.Printf("[2/5] Sorting and compiling into Format 1 binary index (AEGISDB)...\n")
	sortedEntries := dataset.Sorted(entriesMap)
	rawBytes, err := dataset.Compile(sortedEntries)
	if err != nil {
		return fmt.Errorf("binary compilation failed: %w", err)
	}
	fmt.Printf("      Compiled raw binary index: %d bytes (%.2f MB)\n", len(rawBytes), float64(len(rawBytes))/1048576)

	fmt.Printf("[3/5] Compressing dataset with deterministic gzip...\n")
	gzBytes, err := release.Compress(rawBytes)
	if err != nil {
		return fmt.Errorf("compression failed: %w", err)
	}
	fmt.Printf("      Compressed artifact size: %d bytes (%.2f MB)\n", len(gzBytes), float64(len(gzBytes))/1048576)

	// Nothing on disk changes until the config store confirms that no service
	// owns the runtime and the Commitment Guard is off.
	fmt.Printf("[4/5] Checking the service and Commitment Guard...\n")
	if _, err := os.Stat(*configPath); err != nil {
		return fmt.Errorf("cannot read AEGIS config (set up AEGIS first): %w", err)
	}
	dataDir := filepath.Dir(*configPath)
	intelligenceDir := filepath.Join(dataDir, "intelligence")
	if *keyPath == "" {
		*keyPath = filepath.Join(dataDir, "keys", "database.key")
	}

	var versionStr string
	activated := false
	err = config.NewStore(*configPath).Update(func(c *config.Config) error {
		privKey, err := readKey(*keyPath)
		if err != nil {
			return err
		}
		var trust intelligence.Trust
		if privKey != nil {
			trust = localTrust(*repoName, privKey)
		}

		// A different trust anchor, or a dataset with none, belongs to another source.
		foreign := c.Intelligence != (intelligence.Trust{}) && c.Intelligence != trust
		if c.Intelligence == (intelligence.Trust{}) {
			if _, err := os.Stat(filepath.Join(intelligenceDir, "CURRENT.json")); err == nil {
				foreign = true
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		if foreign && !*replace {
			return fmt.Errorf("another blocklist is installed; importing would replace all of it and stop its updates. " +
				"Add single domains as custom rules instead, or run again with -replace")
		}

		if privKey == nil {
			if privKey, err = createKey(*keyPath); err != nil {
				return err
			}
			trust = localTrust(*repoName, privKey)
		}
		pubKey := privKey.Public().(ed25519.PublicKey)
		c.Intelligence = trust
		if err := c.Validate(); err != nil {
			return err
		}

		fmt.Printf("[5/5] Signing and activating the dataset...\n")
		now := time.Now().UTC()
		versionStr = now.Format("20060102150405")
		versionNum, _ := strconv.ParseUint(versionStr, 10, 64)

		manifest := release.Manifest{
			SchemaVersion:        1,
			DatasetVersion:       versionNum,
			CreatedAt:            now.Format(time.RFC3339),
			MinimumClientVersion: release.ClientVersion,
			FormatVersion:        1,
			NormalizationVersion: 1,
			CategoryDefinitions:  dataset.Categories,
			DomainCount:          uniqueCount,
			CompressedSize:       int64(len(gzBytes)),
			UncompressedSize:     int64(len(rawBytes)),
			ArtifactSHA256:       release.Hash(gzBytes),
			DatasetSHA256:        release.Hash(rawBytes),
			ArtifactName:         release.ArtifactName,
			ArtifactURL:          release.AssetURL(*repoName, release.Tag(versionNum), release.ArtifactName),
			ReleaseTag:           release.Tag(versionNum),
			SigningKeyID:         trust.KeyID,
			SourceSummary: []release.SourceSummary{{
				ID:           "local-monthly-database",
				Accepted:     uniqueCount,
				Unique:       uniqueCount,
				DownloadSize: int64(len(rawBytes)),
			}},
		}

		manifestBytes, err := release.Encode(manifest)
		if err != nil {
			return fmt.Errorf("manifest encoding failed: %w", err)
		}
		if err := os.MkdirAll(intelligenceDir, 0700); err != nil {
			return fmt.Errorf("failed to create intelligence directory: %w", err)
		}
		store := updater.Store{
			Dir:        intelligenceDir,
			Repository: *repoName,
			Keys:       map[string]ed25519.PublicKey{trust.KeyID: pubKey},
		}
		if err := store.Activate(manifestBytes, release.Sign(manifestBytes, privKey), gzBytes); err != nil {
			return fmt.Errorf("dataset activation failed: %w", err)
		}
		activated = true
		return nil
	})
	if errors.Is(err, config.ErrRuntimeActive) {
		return fmt.Errorf("the AEGIS service is running; stop it, then import again. Nothing was changed")
	}
	if err != nil {
		if err.Error() == "POLICY_LOCKED" {
			return fmt.Errorf("the Commitment Guard is active, so the blocklist cannot be changed. Nothing was changed")
		}
		if activated {
			return fmt.Errorf("dataset written but its trust setting could not be saved; run the import again: %w", err)
		}
		return err
	}

	fmt.Println()
	fmt.Println("=======================================================================")
	fmt.Println("  SUCCESS! Local Database Compiled & Activated in AEGIS")
	fmt.Println("=======================================================================")
	fmt.Printf("  • Version:      %s\n", versionStr)
	fmt.Printf("  • Total Domains: %d\n", uniqueCount)
	fmt.Printf("  • Category:     %s (Bit %d)\n", *category, mask)
	fmt.Printf("  • Subdomain:    %v\n", matchSubdomains)
	fmt.Printf("  • Storage:      %s\n", intelligenceDir)
	fmt.Println("=======================================================================")
	fmt.Println("Start the AEGIS service to begin filtering with this list.")
	return nil
}

// readKey returns nil when no key exists yet. A damaged key is never overwritten.
func readKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read signing key: %w", err)
	}
	if len(data) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("signing key %s is damaged; move it aside and try again", path)
	}
	return ed25519.PrivateKey(data), nil
}

func createKey(path string) (ed25519.PrivateKey, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate Ed25519 key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("failed to create key directory: %w", err)
	}
	if err := os.WriteFile(path, key, 0600); err != nil {
		return nil, fmt.Errorf("failed to save signing key: %w", err)
	}
	return key, nil
}

func localTrust(repository string, key ed25519.PrivateKey) intelligence.Trust {
	pub := key.Public().(ed25519.PublicKey)
	return intelligence.Trust{
		Repository: repository,
		KeyID:      release.KeyID(pub),
		PublicKey:  base64.StdEncoding.EncodeToString(pub),
	}
}
