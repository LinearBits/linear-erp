package config

import "time"

const (
	// A shop backs up every night, so a day and a half means one night was missed.
	shopBackupMaxAge = 36 * time.Hour
	// The hosted backup job is weekly.
	hostedBackupMaxAge = 8 * 24 * time.Hour
)

// backupMaxAge is BACKUP_MAX_AGE_HOURS, or what fits how this server is backed up.
func backupMaxAge(hours int) time.Duration {
	switch {
	case hours != 0:
		return time.Duration(hours) * time.Hour
	case isSingleUnitMode():
		return shopBackupMaxAge
	default:
		return hostedBackupMaxAge
	}
}
