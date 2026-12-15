package seed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/config"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// CountSeedRecords returns (userCount, moduleCount) from seed data files.
// Used for audit metadata.
func CountSeedRecords(seedDataDir, profile string) (userCount, moduleCount int, err error) {
	if profile == "" {
		profile = DefaultSeedProfile
	}
	seedDataDir, err = metadataSeedDataDir(seedDataDir, profile)
	if err != nil {
		return 0, 0, err
	}
	users, err := loadAllUsers(seedDataDir, profile)
	if err != nil {
		return 0, 0, fmt.Errorf("count seed users: %w", err)
	}
	userCount = len(users)
	// Modules: merged across profile root + tenant + company sources.
	mods, err := LoadMergedJSON(seedDataDir, profile, "modules.json")
	if err != nil {
		return 0, 0, fmt.Errorf("count seed modules: %w", err)
	}
	return userCount, len(mods), nil
}

// ComputeSeedFilesChecksum returns SHA-256 hex of concatenated seed file contents (sorted by path).
// Walks the same merged source paths used at seed time (common, profile, tenant, company).
// Used for audit trail.
func ComputeSeedFilesChecksum(seedDataDir, profile string) (string, error) {
	if profile == "" {
		profile = DefaultSeedProfile
	}
	seedDataDir, err := metadataSeedDataDir(seedDataDir, profile)
	if err != nil {
		return "", err
	}

	layout, err := discoverSeedLayout(seedDataDir, profile)
	if err != nil {
		return "", err
	}
	pathMap := make(map[string]string)
	addSource := func(src jsonArraySource) error {
		if src.Path == "" {
			return nil
		}
		if _, err := os.Lstat(src.Path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("stat seed file %s: %w", src.Path, err)
		}
		root := src.Root
		if root == "" {
			root = seedDataDir
		}
		pathMap[src.Path] = root
		return nil
	}

	steps, err := seedStepsFromRoot(seedDataDir, profile)
	if err != nil {
		return "", fmt.Errorf("list seed steps: %w", err)
	}
	for _, step := range steps {
		for _, src := range layout.entitySources(step.FileName) {
			if err := addSource(src); err != nil {
				return "", err
			}
		}
	}
	for _, src := range layout.authSources("users.json") {
		if err := addSource(src); err != nil {
			return "", err
		}
	}
	for _, src := range layout.authSources("user_roles.json") {
		if err := addSource(src); err != nil {
			return "", err
		}
	}

	paths := make([]string, 0, len(pathMap))
	for p := range pathMap {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	h := sha256.New()
	for _, p := range paths {
		data, err := secureReadFileAt(pathMap[p], p)
		if err != nil {
			return "", fmt.Errorf("checksum seed file %s: %w", p, err)
		}
		h.Write(data)
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("no seed files found for profile %q", profile)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func metadataSeedDataDir(seedDataDir, profile string) (string, error) {
	if seedDataDir != "" {
		return seedDataDir, nil
	}
	if envDir := strings.TrimSpace(os.Getenv("SEED_DATA_DIR")); envDir != "" {
		return envDir, nil
	}
	return AutoDetectSeedDataDir(profile)
}

// PrintLoginInstructions reads the resolved profile users seed file and prints how to log in.
// Call after a successful SeedUsers. seedDataDir may be empty to auto-detect.
func PrintLoginInstructions(seedDataDir string) {
	profile := ResolveProfile()
	if seedDataDir == "" {
		seedDataDir = os.Getenv("SEED_DATA_DIR")
	}
	if seedDataDir == "" {
		var err error
		seedDataDir, err = AutoDetectSeedDataDir(profile)
		if err != nil {
			return
		}
	}
	usersPath, err := ResolveUsersJSONPath(seedDataDir, profile)
	if err != nil {
		return
	}
	data, err := os.ReadFile(usersPath) // #nosec G304
	if err != nil {
		return
	}
	var users []map[string]any
	if json.Unmarshal(data, &users) != nil || len(users) == 0 {
		return
	}
	emails := make([]string, 0, len(users))
	for _, u := range users {
		if email, _ := u["email"].(string); email != "" {
			emails = append(emails, email)
		}
	}
	if len(emails) == 0 {
		return
	}
	passwordHint := "passwords come from SEED_DEV_USER_PASSWORD or users.json; tenant_demo may use SEED_DEMO_USER_PASSWORD"
	if override := strings.TrimSpace(ResolveDevSeedUserPassword()); override != "" {
		passwordHint = "non-demo passwords use SEED_DEV_USER_PASSWORD; tenant_demo may use SEED_DEMO_USER_PASSWORD" // #nosec G101
	}
	if SecretsRequired() {
		passwordHint = "deploy-grade: passwords come from SEED_DEV_USER_PASSWORD (or users.json) for non-demo users; tenant_demo uses SEED_DEMO_USER_PASSWORD" // #nosec G101
	}
	lctx := logging.WithOperation(logging.RootContext("seed", "metadata"), "seed", "login_instructions")
	logging.InfraEvent(
		lctx, slog.LevelInfo, "seed.login.instructions",
		slog.Int("email_count", len(emails)),
		slog.String("seed_auth_hint", passwordHint),
	)
}

// RecordSeedMetadata inserts a row into seed_metadata for traceability.
// Records profile, mode, app_env, user_count, module_count, files_checksum, app_version.
func RecordSeedMetadata(
	ctx context.Context,
	db *pgxpool.Pool,
	profile, mode string,
	userCount, moduleCount int,
	filesChecksum, appVersion string,
) error {
	appEnv := string(config.ProcessEnv())
	_, err := db.Exec(
		ctx,
		`INSERT INTO seed_metadata (run_at, profile, mode, app_env, user_count, module_count, files_checksum, app_version)
		 VALUES (now(), $1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''))`,
		profile,
		mode,
		appEnv,
		userCount,
		moduleCount,
		filesChecksum,
		appVersion,
	)
	return err
}
