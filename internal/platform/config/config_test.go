// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/plugin/kind"
)

var (
	testKEK  = base64.StdEncoding.EncodeToString(make([]byte, kekSize))
	testKEK1 = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, kekSize))
	testKEK2 = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, kekSize))
)

// testGCPKMSKey is the resource name of a Cloud KMS CryptoKey.
const testGCPKMSKey = "projects/my-project/locations/global/keyRings/my/cryptoKeys/kek"

// testAWSKMSKey is the ARN of an AWS KMS key.
const testAWSKMSKey = "arn:aws:kms:us-east-1:111122223333:key/1234abcd-12ab-34cd-56ef-1234567890ab"

// minimal is the smallest valid environment.
func minimal() map[string]string {
	return map[string]string{
		"MY_HOST":         "social.example.org",
		"MY_DATABASE_URL": "file:my.db",
		"MY_KEK":          testKEK,
	}
}

func with(base map[string]string, kv ...string) map[string]string {
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == unset {
			delete(base, kv[i])
			continue
		}
		base[kv[i]] = kv[i+1]
	}
	return base
}

const unset = "\x00"

func source(env map[string]string, files map[string]string) Source {
	return Source{
		LookupEnv: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := files[p]; ok {
				return []byte(s), nil
			}
			return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
		},
	}
}

// defaultRateLimits are the defaults of the rate_limit_* settings (ADR-0019 §5).
var defaultRateLimits = RateLimits{
	AnonymousRequests: 300, AccountRequests: 1500, Posts: 300, MediaUploads: 30, PostSearches: 30,
	RemoteLookups: 30, Reports: 30, EventCreations: 10, EventInvitations: 100, VoiceInvitations: 100,
}

func TestLoadValid(t *testing.T) {
	kek := make([]byte, kekSize)
	tests := []struct {
		name  string
		env   map[string]string
		files map[string]string
		want  Config
	}{
		{
			name: "defaults",
			env:  minimal(),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "file overrides defaults and env overrides file",
			env:  with(minimal(), "MY_CONFIG", "my.toml", "MY_QUEUE", "cloudtasks", "MY_QUEUE_CLOUDTASKS_QUEUE", "projects/p/locations/asia-northeast1/queues/my-jobs", "MY_QUEUE_CLOUDTASKS_SERVICE_ACCOUNT", "tasks@p.iam.gserviceaccount.com"),
			files: map[string]string{"my.toml": `
account_domain = "example.org"
source_url = "https://git.example.org/fork/my"
web_origin = "http://localhost:5173"
role = "web"
queue = "db"
database = "postgres"
listen = "127.0.0.1:9000"
`},
			want: Config{
				Host: "social.example.org", AccountDomain: "example.org", SourceURL: "https://git.example.org/fork/my", WebOrigin: "http://localhost:5173", Role: RoleWeb, Listen: "127.0.0.1:9000", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "postgres", DatabaseURL: "file:my.db", DatabaseAcquireTimeout: DefaultDatabaseAcquireTimeout, Queue: "cloudtasks", QueueCloudTasksQueue: "projects/p/locations/asia-northeast1/queues/my-jobs", QueueCloudTasksServiceAccount: "tasks@p.iam.gserviceaccount.com", QueueCloudTasksURL: "https://social.example.org", QueueCloudTasksDispatchDeadline: DefaultCloudTasksDispatchDeadline, Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name:  "secrets from _FILE",
			env:   with(minimal(), "MY_DATABASE_URL", unset, "MY_DATABASE_URL_FILE", "/mnt/db-url", "MY_KEK", unset, "MY_KEK_FILE", "/mnt/kek"),
			files: map[string]string{"/mnt/db-url": "postgres://db/my\n", "/mnt/kek": testKEK + "\n"},
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "postgres://db/my", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "previous KEKs",
			env:  with(minimal(), "MY_KEK_PREVIOUS", testKEK1+", "+testKEK2),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
				PreviousKEKs: [][]byte{bytes.Repeat([]byte{1}, kekSize), bytes.Repeat([]byte{2}, kekSize)},
			},
		},
		{
			name: "Cloud KMS with the local KEK only decrypting",
			env: with(minimal(), "MY_KEY_MANAGER", "gcpkms", "MY_KMS_KEY", testGCPKMSKey+"-2", "MY_KMS_KEY_PREVIOUS", testGCPKMSKey,
				"MY_KEK", unset, "MY_KEK_PREVIOUS", testKEK1),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "gcpkms", KMSKey: testGCPKMSKey + "-2", PreviousKMSKeys: []string{testGCPKMSKey}, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
				PreviousKEKs: [][]byte{bytes.Repeat([]byte{1}, kekSize)},
			},
		},
		{
			name: "AWS KMS with an alias and the local KEK only decrypting",
			env: with(minimal(), "MY_KEY_MANAGER", "awskms", "MY_KMS_KEY", "alias/my-kek", "MY_KMS_KEY_PREVIOUS", testAWSKMSKey,
				"MY_KEK", unset, "MY_KEK_PREVIOUS", testKEK1),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "awskms", KMSKey: "alias/my-kek", PreviousKMSKeys: []string{testAWSKMSKey}, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
				PreviousKEKs: [][]byte{bytes.Repeat([]byte{1}, kekSize)},
			},
		},
		{
			name: "smtp mailer",
			env: with(minimal(), "MY_MAIL", "smtp", "MY_MAIL_FROM", "noreply@social.example.org", "MY_MAIL_SMTP_HOST", "smtp.example.org",
				"MY_MAIL_SMTP_PORT", "2525", "MY_MAIL_SMTP_USERNAME", "mailer", "MY_MAIL_SMTP_PASSWORD", "hunter3"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "smtp", MailFrom: "noreply@social.example.org", SMTPHost: "smtp.example.org",
				SMTPPort: 2525, SMTPUsername: "mailer", SMTPPassword: "hunter3", Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name:  "captcha with the secret key from _FILE",
			env:   with(minimal(), "MY_CAPTCHA", "turnstile", "MY_CAPTCHA_SITE_KEY", "0x4AAA-site", "MY_CAPTCHA_SECRET_KEY_FILE", "/mnt/captcha"),
			files: map[string]string{"/mnt/captcha": "0x4AAA-secret\n"},
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587,
				Captcha: "turnstile", CaptchaSiteKey: "0x4AAA-site", CaptchaSecretKey: "0x4AAA-secret", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "host with port",
			env:  with(minimal(), "MY_HOST", "localhost:3000"),
			want: Config{
				Host: "localhost:3000", AccountDomain: "localhost:3000", SourceURL: DefaultSourceURL, WebOrigin: "https://localhost:3000", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "trusted proxies",
			env: with(minimal(), "MY_TRUSTED_PROXIES", "10.1.2.3/8, 2001:db8::/32,192.0.2.10, ::ffff:198.51.100.0/120, 2001:db8::1",
				"MY_TRUSTED_PROXY_HEADER", "forwarded"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production",
				TrustedProxies: []netip.Prefix{
					netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("192.0.2.10/32"),
					netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("2001:db8::1/128"),
				},
				TrustedProxyHeader: "forwarded",
				MetricsExporter:    "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "webhook and login provider destinations",
			env: with(minimal(), "MY_WEBHOOK_ALLOWED_DESTINATIONS", "n8n.internal, 10.0.0.0/8,192.0.2.10, chat.corp.example",
				"MY_LOGIN_PROVIDER_ALLOWED_DESTINATIONS", "keycloak.internal, 172.16.0.0/12"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				WebhookAllowedHosts:          []string{"n8n.internal", "chat.corp.example"},
				WebhookAllowedPrefixes:       []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.10/32")},
				LoginProviderAllowedHosts:    []string{"keycloak.internal"},
				LoginProviderAllowedPrefixes: []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")},
				MetricsExporter:              "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "push destinations in the development profile",
			env:  with(minimal(), "MY_PROFILE", "development", "MY_PUSH_ALLOWED_DESTINATIONS", "localhost, 127.0.0.0/8"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "development", TrustedProxyHeader: "x-forwarded-for",
				PushAllowedHosts:    []string{"localhost"},
				PushAllowedPrefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
				MetricsExporter:     "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "development", OTLPAuth: "none",
			},
		},
		{
			name: "billing imports",
			env: with(minimal(), "MY_BILLING_SOURCES", "gcp, aws", "MY_BILLING_AWS_MAX_REQUESTS_PER_DAY", "2",
				"MY_BILLING_AWS_MAX_REQUESTS_PER_MONTH", "40",
				"MY_BILLING_GCP_TABLE", " my-billing.billing_export.gcp_billing_export_v1_012345_6789AB_CDEF01 ",
				"MY_BILLING_GCP_QUERY_PROJECT", "my-queries", "MY_BILLING_GCP_PROJECTS", "my-social, my-media",
				"MY_BILLING_GCP_LABEL", "app=my", "MY_BILLING_GCP_MAX_BYTES_BILLED", "5368709120"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				BillingSources: []string{"gcp", "aws"}, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 2, BillingAWSMaxRequestsPerMonth: 40, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none",
				BillingGCPMethod: "bigquery", BillingGCPTable: "my-billing.billing_export.gcp_billing_export_v1_012345_6789AB_CDEF01",
				BillingGCPQueryProject: "my-queries", BillingGCPProjects: []string{"my-social", "my-media"}, BillingGCPLabel: "app=my",
				BillingGCPMaxBytesBilled: 5 << 30,
				KeyManager:               "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "AWS billing import of linked accounts through a role",
			env: with(minimal(), "MY_BILLING_SOURCES", "aws", "MY_BILLING_AWS_METRIC", "UnblendedCost",
				"MY_BILLING_AWS_FILTER", "linked_account", "MY_BILLING_AWS_LINKED_ACCOUNTS", "111122223333, 444455556666",
				"MY_BILLING_AWS_TAG", "app = my", "MY_BILLING_AWS_ROLE_ARN", "arn:aws:iam::123456789012:role/my-billing"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				BillingSources: []string{"aws"}, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "UnblendedCost",
				BillingAWSFilter: "linked_account", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, BillingAWSLinkedAccounts: []string{"111122223333", "444455556666"}, BillingAWSTag: "app = my",
				BillingAWSRoleARN: "arn:aws:iam::123456789012:role/my-billing",
				KeyManager:        "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "Google Cloud billing import of a budget",
			env: with(minimal(), "MY_BILLING_SOURCES", "gcp", "MY_BILLING_GCP_METHOD", "budget",
				"MY_BILLING_GCP_BUDGET_SUBSCRIPTION", " projects/my-billing/subscriptions/my-billing-budget "),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.", Stream: "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				BillingSources: []string{"gcp"}, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none",
				BillingGCPMethod: "budget", BillingGCPMaxBytesBilled: 1 << 30, BillingGCPBudgetSubscription: "projects/my-billing/subscriptions/my-billing-budget",
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "stream on SNS",
			env: with(minimal(), "MY_ROLE", "web", "MY_STREAM", "sns",
				"MY_STREAM_SNS_TOPIC_ARN", "arn:aws:sns:us-east-1:123456789012:my-stream", "MY_STREAM_SNS_QUEUE_PREFIX", "my-stream"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleWeb, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.",
				Stream: "sns", StreamSNSTopicARN: "arn:aws:sns:us-east-1:123456789012:my-stream", StreamSQSQueuePrefix: "my-stream",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "stream on Pub/Sub",
			env: with(minimal(), "MY_ROLE", "web", "MY_STREAM", "pubsub",
				"MY_STREAM_PUBSUB_TOPIC", "projects/my-project/topics/my-stream", "MY_STREAM_PUBSUB_SUBSCRIPTION_PREFIX", "my-stream"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleWeb, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.",
				Stream: "pubsub", StreamPubSubTopic: "projects/my-project/topics/my-stream", StreamPubSubSubscriptionPrefix: "my-stream",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "stream on NATS with the URL from _FILE",
			env: with(minimal(), "MY_STREAM", "nats", "MY_STREAM_NATS_URL_FILE", "/mnt/nats-url",
				"MY_STREAM_NATS_TLS_CA_FILE", "/etc/nats/ca.pem", "MY_STREAM_NATS_CREDS_FILE", "/mnt/my.creds", "MY_STREAM_NATS_SUBJECT_PREFIX", "tenant-a.my."),
			files: map[string]string{"/mnt/nats-url": "tls://test-token@nats-1:4222,tls://test-token@nats-2:4222\n"},
			want: Config{ //nolint:gosec // G101: made-up values of the test
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "sqlite", DatabaseURL: "file:my.db", Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:",
				Stream: "nats", StreamNATSURL: "tls://test-token@nats-1:4222,tls://test-token@nats-2:4222", StreamNATSTLSCAFile: "/etc/nats/ca.pem", StreamNATSCredsFile: "/mnt/my.creds", StreamNATSSubjectPrefix: "tenant-a.my.",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "queue on Cloud Tasks with the defaults",
			env: with(minimal(), "MY_DATABASE", "postgres", "MY_DATABASE_URL", "postgres://db:5432/my", "MY_QUEUE", "cloudtasks",
				"MY_QUEUE_CLOUDTASKS_QUEUE", "projects/my-project/locations/asia-northeast1/queues/my-jobs",
				"MY_QUEUE_CLOUDTASKS_SERVICE_ACCOUNT", "my-tasks@my-project.iam.gserviceaccount.com"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "postgres", DatabaseURL: "postgres://db:5432/my", DatabaseAcquireTimeout: DefaultDatabaseAcquireTimeout, Queue: "cloudtasks", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.",
				QueueCloudTasksQueue: "projects/my-project/locations/asia-northeast1/queues/my-jobs", QueueCloudTasksURL: "https://social.example.org",
				QueueCloudTasksServiceAccount: "my-tasks@my-project.iam.gserviceaccount.com", QueueCloudTasksDispatchDeadline: 10 * time.Minute,
				Stream:    "hub",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
		{
			name: "stream on PostgreSQL with a direct connection",
			env: with(minimal(), "MY_DATABASE", "postgres", "MY_DATABASE_URL", "postgres://pooler:6543/my", "MY_STREAM", "postgres",
				"MY_STREAM_POSTGRES_URL", "postgres://db:5432/my"),
			want: Config{
				Host: "social.example.org", AccountDomain: "social.example.org", SourceURL: DefaultSourceURL, WebOrigin: "https://social.example.org", Role: RoleAll, Listen: ":8080", TLS: "off", TLSHTTPListen: ":80", TLSACMEDirectory: DefaultTLSACMEDirectory, MaintenanceRetryAfter: 10 * time.Minute,
				DB: "postgres", DatabaseURL: "postgres://pooler:6543/my", DatabaseAcquireTimeout: DefaultDatabaseAcquireTimeout, Queue: "db", Blob: "fs", MediaImage: "native", MediaVideo: "native", MediaAudio: "native", KV: "db", ValkeyKeyPrefix: "my:", StreamNATSSubjectPrefix: "my.",
				Stream: "postgres", StreamPostgresURL: "postgres://db:5432/my",
				BlobFSDir: "blobs", MediaMaxImageBytes: 16 << 20, MediaMaxImageSide: 8192, MediaMaxImagePixels: 7680 * 4320, MediaUnattachedTTL: 24 * time.Hour, MediaReplacedRetention: 720 * time.Hour,
				MediaMaxAVBytes: 100 << 20, MediaUploadBudgetBytes: 256 << 20, MediaMaxVideoDuration: 5 * time.Minute, MediaMaxAudioDuration: 10 * time.Minute, CustomEmojiMaxBytes: 256 << 10, RemoteCustomEmojiMaxBytes: 1 << 20, RelayIngestHourlyLimit: 1000, RateLimits: defaultRateLimits, ExchangeRates: "native", BillingAWSMaxRequestsPerDay: 4, BillingAWSMaxRequestsPerMonth: 120, BillingAWSMetric: "NetUnblendedCost", BillingAWSFilter: "none", BillingGCPMethod: "bigquery", BillingGCPMaxBytesBilled: 1 << 30, PaymentsProvider: "none", PaymentsReconcileInterval: 6 * time.Hour, PaymentsReconcileMaxRequests: 1000, Search: "none", SearchOpenSearchAWSSigning: "off", Voice: "off", VoiceMaxParticipants: 10, VoiceMaxRoomDuration: 4 * time.Hour, VoiceMaxOpenRooms: 10, VoiceTURN: "none", VoiceTURNCredentialTTL: 6 * time.Hour, VoiceICETransportPolicy: "all", VoiceSFUUDPPort: 7882, VoiceSFUTCPPort: 7881, VoiceSFUNodeCapacity: 500, DeadJobRetention: 30 * 24 * time.Hour, JobAttemptRetention: 30 * 24 * time.Hour, DynamicClientUnredeemedTTL: 24 * time.Hour, DynamicClientIdleTTL: 90 * 24 * time.Hour,
				KeyManager: "local", KEK: kek, InstanceSettingsCacheTTL: 10 * time.Second, DEKCacheTTL: 10 * time.Minute, DEKCacheEntries: 1024, Mail: "none", SMTPPort: 587, Captcha: "none", Profile: "production", TrustedProxyHeader: "x-forwarded-for",
				MetricsExporter: "none", MetricsListen: "127.0.0.1:9464", MetricsEMFNamespace: "my",
				LogsExporter: "stderr", TracesExporter: "none", TracesSampleRatio: 0.01, TracesFlush: "batch",
				ErrorsExporter: "none", ErrorsEnvironment: "production", OTLPAuth: "none",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skipExcluded(t, tt.env)
			got, _, err := Load(source(tt.env, tt.files))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("Load() =\n%+v\nwant\n%+v", *got, tt.want)
			}
		})
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		files map[string]string
		file  string
		want  []string // every issue, in order
	}{
		{
			name: "all required missing",
			env:  map[string]string{},
			want: []string{
				"host (MY_HOST): required",
				"database_url (MY_DATABASE_URL): required",
				"kek (MY_KEK): required when key_manager is local",
			},
		},
		{
			name: "invalid values are all listed",
			env: with(minimal(),
				"MY_HOST", "https://Social.example.org/",
				"MY_ACCOUNT_DOMAIN", "10.0.0.1",
				"MY_SOURCE_URL", "http://example.org/my",
				"MY_WEB_ORIGIN", "http://localhost:5173/",
				"MY_ROLE", "both",
				"MY_LISTEN", "8080",
				"MY_DATABASE", "mysql",
				"MY_KEK", "c2hvcnQ=",
			),
			want: []string{
				"host (MY_HOST): must be a domain name with an optional :port, without scheme or path",
				"account_domain (MY_ACCOUNT_DOMAIN): must be a domain name, not an IP address",
				"source_url (MY_SOURCE_URL): must be an absolute https URL without user info or fragment, or a mailto: URI with an email address",
				"web_origin (MY_WEB_ORIGIN): must be an origin: http or https, a host, and an optional port, without path or trailing slash",
				`role (MY_ROLE): unknown value "both"; want one of all, web, worker`,
				"listen (MY_LISTEN): must be host:port, for example :8080 or 127.0.0.1:8080",
				`database (MY_DATABASE): unknown value "mysql"; want one of sqlite, postgres`,
				"kek (MY_KEK): must decode to 32 bytes, got 5",
			},
		},
		{
			name: "upper case host and bad port",
			env:  with(minimal(), "MY_HOST", "Social.example.org", "MY_ACCOUNT_DOMAIN", "example.org:99999"),
			want: []string{
				"host (MY_HOST): must be lower case",
				`account_domain (MY_ACCOUNT_DOMAIN): port "99999" must be a number from 1 to 65535`,
			},
		},
		{
			name: "blob gcs without a bucket",
			env:  with(minimal(), "MY_BLOB", "gcs"),
			want: []string{"blob_gcs_bucket (MY_BLOB_GCS_BUCKET): required when blob is gcs"},
		},
		{
			name: "malformed blob gcs bucket",
			env:  with(minimal(), "MY_BLOB", "gcs", "MY_BLOB_GCS_BUCKET", "My_Bucket"),
			want: []string{"blob_gcs_bucket (MY_BLOB_GCS_BUCKET): must be a bucket name: 3 to 222 lower-case letters, digits, dots, hyphens, and underscores"},
		},
		{
			// The media processors that no build of my has are not values of the media settings.
			name: "media_image vips without an adapter",
			env:  with(minimal(), "MY_MEDIA_IMAGE", "vips"),
			want: []string{`media_image (MY_MEDIA_IMAGE): unknown value "vips"`},
		},
		{
			name: "media_video none without an adapter",
			env:  with(minimal(), "MY_MEDIA_VIDEO", "none"),
			want: []string{`media_video (MY_MEDIA_VIDEO): unknown value "none"`},
		},
		{
			name: "sentry exporter without a DSN",
			env:  with(minimal(), "MY_ERRORS_EXPORTER", "sentry"),
			want: []string{"errors_sentry_dsn (MY_ERRORS_SENTRY_DSN): required when errors_exporter is sentry"},
		},
		{
			name: "invalid error environment",
			env:  with(minimal(), "MY_ERRORS_ENVIRONMENT", "my staging"),
			want: []string{
				"errors_environment (MY_ERRORS_ENVIRONMENT): must be up to 64 letters, digits, dots, hyphens, and underscores, such as staging",
			},
		},
		{
			name: "kv valkey without a URL",
			env:  with(minimal(), "MY_KV", "valkey"),
			want: []string{"valkey_url (MY_VALKEY_URL): required when kv is valkey"},
		},
		{
			name: "blob s3 without a bucket",
			env:  with(minimal(), "MY_BLOB", "s3"),
			want: []string{"blob_s3_bucket (MY_BLOB_S3_BUCKET): required when blob is s3"},
		},
		{
			name: "malformed blob s3 settings",
			env: with(minimal(), "MY_BLOB", "s3", "MY_BLOB_S3_BUCKET", "My_Bucket",
				"MY_BLOB_S3_ENDPOINT", "https://r2.example.com/bucket", "MY_BLOB_S3_REGION", "EU West"),
			want: []string{
				"blob_s3_bucket (MY_BLOB_S3_BUCKET): must be a bucket name",
				"blob_s3_endpoint (MY_BLOB_S3_ENDPOINT): must be an origin",
				"blob_s3_region (MY_BLOB_S3_REGION): must be a region",
			},
		},
		{
			name: "blob prefixes that are no prefix of object names",
			env: with(minimal(), "MY_BLOB", "s3", "MY_BLOB_S3_BUCKET", "media", "MY_BLOB_S3_PREFIX", "tenant-a",
				"MY_BLOB_GCS_PREFIX", "../tenant-a/"),
			want: []string{
				"blob_s3_prefix (MY_BLOB_S3_PREFIX): must be empty or segments",
				"blob_gcs_prefix (MY_BLOB_GCS_PREFIX): must be empty or segments",
			},
		},
		{
			name: "blob s3 access key without its secret",
			env:  with(minimal(), "MY_BLOB", "s3", "MY_BLOB_S3_BUCKET", "media", "MY_BLOB_S3_ACCESS_KEY_ID", "AKIAEXAMPLE"),
			want: []string{"blob_s3_secret_access_key (MY_BLOB_S3_SECRET_ACCESS_KEY): required when blob_s3_access_key_id is set"},
		},
		{
			name: "blob s3 secret without its access key",
			env:  with(minimal(), "MY_BLOB", "s3", "MY_BLOB_S3_BUCKET", "media", "MY_BLOB_S3_SECRET_ACCESS_KEY", "s3cr3t"),
			want: []string{"blob_s3_access_key_id (MY_BLOB_S3_ACCESS_KEY_ID): required when blob_s3_secret_access_key is set"},
		},
		{
			name: "stream valkey without a URL",
			env:  with(minimal(), "MY_STREAM", "valkey"),
			want: []string{"valkey_url (MY_VALKEY_URL): required when stream is valkey"},
		},
		{
			name: "stream postgres without db postgres",
			env:  with(minimal(), "MY_STREAM", "postgres"),
			want: []string{"stream (MY_STREAM): postgres requires database = postgres, not sqlite"},
		},
		{
			name: "stream sns without its topic and queues",
			env:  with(minimal(), "MY_STREAM", "sns"),
			want: []string{
				"stream_sns_topic_arn (MY_STREAM_SNS_TOPIC_ARN): required when stream is sns",
				"stream_sns_queue_prefix (MY_STREAM_SNS_QUEUE_PREFIX): required when stream is sns",
			},
		},
		{
			name: "malformed stream sns settings",
			env: with(minimal(), "MY_STREAM", "sns",
				"MY_STREAM_SNS_TOPIC_ARN", "arn:aws:sqs:us-east-1:123456789012:my-stream", "MY_STREAM_SNS_QUEUE_PREFIX", "my.stream"),
			want: []string{
				`stream_sns_topic_arn (MY_STREAM_SNS_TOPIC_ARN): not the ARN of an SNS topic`,
				`stream_sns_queue_prefix (MY_STREAM_SNS_QUEUE_PREFIX): not 1 to 40 letters`,
			},
		},
		{
			name: "stream pubsub without its topic and subscriptions",
			env:  with(minimal(), "MY_STREAM", "pubsub"),
			want: []string{
				"stream_pubsub_topic (MY_STREAM_PUBSUB_TOPIC): required when stream is pubsub",
				"stream_pubsub_subscription_prefix (MY_STREAM_PUBSUB_SUBSCRIPTION_PREFIX): required when stream is pubsub",
			},
		},
		{
			name: "malformed stream pubsub settings",
			env: with(minimal(), "MY_STREAM", "pubsub",
				"MY_STREAM_PUBSUB_TOPIC", "my-stream", "MY_STREAM_PUBSUB_SUBSCRIPTION_PREFIX", "goog-stream"),
			want: []string{
				"stream_pubsub_topic (MY_STREAM_PUBSUB_TOPIC): not a Pub/Sub topic name",
				"stream_pubsub_subscription_prefix (MY_STREAM_PUBSUB_SUBSCRIPTION_PREFIX): not the start of a Pub/Sub subscription ID",
			},
		},
		{
			name: "stream nats without a URL",
			env:  with(minimal(), "MY_STREAM", "nats"),
			want: []string{"stream_nats_url (MY_STREAM_NATS_URL): required when stream is nats"},
		},
		{
			name: "stream nats URL of another scheme and a prefix with an empty token",
			env: with(minimal(), "MY_STREAM", "nats",
				"MY_STREAM_NATS_URL", "https://user:pass@nats:4222", "MY_STREAM_NATS_SUBJECT_PREFIX", ".my."),
			want: []string{"stream_nats_url (MY_STREAM_NATS_URL): ", "stream_nats_subject_prefix (MY_STREAM_NATS_SUBJECT_PREFIX): "},
		},
		{
			name: "stream nats URL without a host and a prefix with two dots",
			env: with(minimal(), "MY_STREAM", "nats",
				"MY_STREAM_NATS_URL", "nats://", "MY_STREAM_NATS_SUBJECT_PREFIX", "my.."),
			want: []string{"stream_nats_url (MY_STREAM_NATS_URL): ", "stream_nats_subject_prefix (MY_STREAM_NATS_SUBJECT_PREFIX): "},
		},
		{
			name: "stream nats URL with a path and a prefix with a * token",
			env: with(minimal(), "MY_STREAM", "nats",
				"MY_STREAM_NATS_URL", "nats://nats:4222/my", "MY_STREAM_NATS_SUBJECT_PREFIX", "*."),
			want: []string{"stream_nats_url (MY_STREAM_NATS_URL): ", "stream_nats_subject_prefix (MY_STREAM_NATS_SUBJECT_PREFIX): "},
		},
		{
			name: "stream nats URL with a query and a prefix with a > token",
			env: with(minimal(), "MY_STREAM", "nats",
				"MY_STREAM_NATS_URL", "nats://nats:4222?name=my", "MY_STREAM_NATS_SUBJECT_PREFIX", "my.>."),
			want: []string{"stream_nats_url (MY_STREAM_NATS_URL): ", "stream_nats_subject_prefix (MY_STREAM_NATS_SUBJECT_PREFIX): "},
		},
		{
			name: "stream nats URL list with a bad member and a prefix with white space",
			env: with(minimal(), "MY_STREAM", "nats",
				"MY_STREAM_NATS_URL", "nats://nats-1:4222,ws://nats-2:4222", "MY_STREAM_NATS_SUBJECT_PREFIX", "my ."),
			want: []string{"stream_nats_url (MY_STREAM_NATS_URL): ", "stream_nats_subject_prefix (MY_STREAM_NATS_SUBJECT_PREFIX): "},
		},
		{
			name: "queue cloudtasks without its settings on SQLite and the memory KV",
			env:  with(minimal(), "MY_QUEUE", "cloudtasks", "MY_KV", "memory"),
			want: []string{
				"queue_cloudtasks_queue (MY_QUEUE_CLOUDTASKS_QUEUE): required when queue is cloudtasks",
				"queue_cloudtasks_service_account (MY_QUEUE_CLOUDTASKS_SERVICE_ACCOUNT): required when queue is cloudtasks",
				"queue (MY_QUEUE): cloudtasks keeps the jobs in the database and requires database = postgres, not sqlite",
				"queue (MY_QUEUE): cloudtasks claims the periods of the periodic jobs in the KV and requires kv = db or valkey, not memory",
			},
		},
		{
			name: "malformed queue cloudtasks settings",
			env: with(minimal(), "MY_DATABASE", "postgres", "MY_QUEUE", "cloudtasks",
				"MY_QUEUE_CLOUDTASKS_QUEUE", "my-jobs", "MY_QUEUE_CLOUDTASKS_URL", "https://my.example/_internal/jobs",
				"MY_QUEUE_CLOUDTASKS_SERVICE_ACCOUNT", "Tasks <tasks@my-project.iam.gserviceaccount.com>",
				"MY_QUEUE_CLOUDTASKS_DISPATCH_DEADLINE", "5m"),
			want: []string{
				"queue_cloudtasks_queue (MY_QUEUE_CLOUDTASKS_QUEUE): must be the resource name of a Cloud Tasks queue",
				"queue_cloudtasks_url (MY_QUEUE_CLOUDTASKS_URL): must be an absolute https URL without a path",
				"queue_cloudtasks_service_account (MY_QUEUE_CLOUDTASKS_SERVICE_ACCOUNT): must be a bare email address",
				"queue_cloudtasks_dispatch_deadline (MY_QUEUE_CLOUDTASKS_DISPATCH_DEADLINE): must be longer than the 5m0s lease of a job run",
			},
		},
		{
			name: "unknown stream broker",
			env:  with(minimal(), "MY_STREAM", "kafka"),
			want: []string{`stream (MY_STREAM): unknown value "kafka"`},
		},
		{
			name: "valkey URLs",
			env:  with(minimal(), "MY_KV", "valkey", "MY_VALKEY_URL", "http://cache:6379"),
			want: []string{"valkey_url (MY_VALKEY_URL): valkey: invalid URL scheme: http"},
		},
		{
			name: "valkey URL that skips TLS verification",
			env:  with(minimal(), "MY_KV", "valkey", "MY_VALKEY_URL", "valkeys://cache:6379?skip_verify=true"),
			want: []string{"valkey_url (MY_VALKEY_URL): valkey: skip_verify is refused"},
		},
		{
			name: "valkey CA file without TLS",
			env:  with(minimal(), "MY_KV", "valkey", "MY_VALKEY_URL", "valkey://cache:6379/2", "MY_VALKEY_TLS_CA_FILE", "/etc/ca.pem"),
			want: []string{"valkey_tls_ca_file (MY_VALKEY_TLS_CA_FILE): needs a valkeys:// or rediss:// valkey_url"},
		},
		{
			name: "media limits",
			env:  with(minimal(), "MY_MEDIA_MAX_IMAGE_BYTES", "0", "MY_MEDIA_MAX_IMAGE_SIDE", "big", "MY_MEDIA_UNATTACHED_RETENTION", "1 day"),
			want: []string{
				"media_max_image_bytes (MY_MEDIA_MAX_IMAGE_BYTES): must be a whole number from 1 to 2147483647",
				"media_max_image_side (MY_MEDIA_MAX_IMAGE_SIDE): must be a whole number from 1 to 2147483647",
				"media_unattached_retention (MY_MEDIA_UNATTACHED_RETENTION): must be a positive Go duration, for example 24h or 90m",
			},
		},
		{
			name: "malformed previous KEK",
			env:  with(minimal(), "MY_KEK_PREVIOUS", testKEK1+",c2hvcnQ="),
			want: []string{"kek_previous (MY_KEK_PREVIOUS): key #2 must decode to 32 bytes, got 5"},
		},
		{
			name: "previous KEK repeats the current one",
			env:  with(minimal(), "MY_KEK_PREVIOUS", testKEK1+","+testKEK),
			want: []string{"kek_previous (MY_KEK_PREVIOUS): must not repeat a key or contain the current kek"},
		},
		{
			name: "previous KEK given twice",
			env:  with(minimal(), "MY_KEK_PREVIOUS", testKEK1+", "+testKEK1),
			want: []string{"kek_previous (MY_KEK_PREVIOUS): must not repeat a key or contain the current kek"},
		},
		{
			name: "Cloud KMS keys with a version or of another KMS",
			env: with(minimal(), "MY_KEY_MANAGER", "gcpkms", "MY_KMS_KEY", testGCPKMSKey+"/cryptoKeyVersions/1",
				"MY_KMS_KEY_PREVIOUS", "arn:aws:kms:us-east-1:111122223333:key/1234abcd-12ab-34cd-56ef-1234567890ab", "MY_KEK", unset),
			want: []string{
				`kms_key (MY_KMS_KEY): "` + testGCPKMSKey + `/cryptoKeyVersions/1" must name the CryptoKey without a version (drop /cryptoKeyVersions/...)`,
				`kms_key_previous (MY_KMS_KEY_PREVIOUS): "arn:aws:kms:us-east-1:111122223333:key/1234abcd-12ab-34cd-56ef-1234567890ab" must be the resource name of a Cloud KMS CryptoKey, projects/{project}/locations/{location}/keyRings/{ring}/cryptoKeys/{key}`,
			},
		},
		{
			name: "local KEK with keys of a KMS that only decrypt",
			env:  with(minimal(), "MY_KMS_KEY", testGCPKMSKey, "MY_KMS_KEY_PREVIOUS", "alias/my-kek"),
			want: []string{
				`kms_key_previous (MY_KMS_KEY_PREVIOUS): "alias/my-kek" must be a key of the same KMS as the first of kms_key and kms_key_previous, to decrypt with it`,
			},
		},
		{
			name: "AWS KMS keys malformed, AWS managed, or of another KMS",
			env: with(minimal(), "MY_KEY_MANAGER", "awskms", "MY_KMS_KEY", "alias/aws/ebs",
				"MY_KMS_KEY_PREVIOUS", testGCPKMSKey+", kek", "MY_KEK", unset),
			want: []string{
				`kms_key (MY_KMS_KEY): "alias/aws/ebs" must not be an AWS managed key (alias/aws/...): create a customer managed key`,
				`kms_key_previous (MY_KMS_KEY_PREVIOUS): "` + testGCPKMSKey + `" must be the ARN, an alias (alias/...), or the key ID of an AWS KMS key`,
				`kms_key_previous (MY_KMS_KEY_PREVIOUS): "kek" must be the ARN, an alias (alias/...), or the key ID of an AWS KMS key`,
			},
		},
		{
			name: "local KEK with malformed keys of AWS KMS that only decrypt",
			env:  with(minimal(), "MY_KMS_KEY_PREVIOUS", "alias/my-kek, "+testGCPKMSKey),
			want: []string{
				`kms_key_previous (MY_KMS_KEY_PREVIOUS): "` + testGCPKMSKey + `" must be a key of the same KMS as the first of kms_key and kms_key_previous, to decrypt with it`,
			},
		},
		{
			name: "KMS keys too long, repeated, or malformed",
			env: with(minimal(), "MY_KMS_KEY", strings.Repeat("k", 249), "MY_KMS_KEY_PREVIOUS", testGCPKMSKey+", "+testGCPKMSKey,
				"MY_KMS_DEK_CACHE_TTL", "-1m", "MY_KMS_DEK_CACHE_ENTRIES", "-1"),
			want: []string{
				"kms_key (MY_KMS_KEY): must be at most 248 bytes, got 249",
				"kms_dek_cache_ttl (MY_KMS_DEK_CACHE_TTL): must be 0 or a positive Go duration, for example 4h or 90m",
				"kms_dek_cache_entries (MY_KMS_DEK_CACHE_ENTRIES): must be a whole number from 0 to 2147483647",
				"kms_key_previous (MY_KMS_KEY_PREVIOUS): must not repeat a key or contain the current kms_key",
			},
		},
		{
			name: "malformed trusted proxies",
			env:  with(minimal(), "MY_TRUSTED_PROXIES", "10.0.0.0/8, 10.0.0.0/33", "MY_TRUSTED_PROXY_HEADER", "x-real-ip"),
			want: []string{
				`trusted_proxies (MY_TRUSTED_PROXIES): entry #2 "10.0.0.0/33" must be a CIDR such as 10.0.0.0/8 or an IP address`,
				`trusted_proxy_header (MY_TRUSTED_PROXY_HEADER): unknown value "x-real-ip"; want one of x-forwarded-for, forwarded`,
			},
		},
		{
			name: "unknown billing source",
			env:  with(minimal(), "MY_BILLING_SOURCES", "aws, azure"),
			want: []string{`billing_sources (MY_BILLING_SOURCES): "azure" is not a billing source; use aws, gcp, cloudflare, or plugin, comma-separated`},
		},
		{
			name: "repeated billing source",
			env:  with(minimal(), "MY_BILLING_SOURCES", "aws,aws"),
			want: []string{`billing_sources (MY_BILLING_SOURCES): "aws" is listed twice`},
		},
		{
			name: "Google Cloud billing import without its table",
			env:  with(minimal(), "MY_BILLING_SOURCES", "gcp"),
			want: []string{`billing_gcp_table (MY_BILLING_GCP_TABLE): required when billing_sources includes gcp and billing_gcp_method is bigquery`},
		},
		{
			name: "Cloudflare billing import without its account and token",
			env:  with(minimal(), "MY_BILLING_SOURCES", "cloudflare"),
			want: []string{
				`billing_cloudflare_account_id (MY_BILLING_CLOUDFLARE_ACCOUNT_ID): required when billing_sources includes cloudflare`,
				`billing_cloudflare_api_token (MY_BILLING_CLOUDFLARE_API_TOKEN): required when billing_sources includes cloudflare`,
			},
		},
		{
			name: "malformed Cloudflare account ID",
			env:  with(minimal(), "MY_BILLING_SOURCES", "cloudflare", "MY_BILLING_CLOUDFLARE_ACCOUNT_ID", "my-account", "MY_BILLING_CLOUDFLARE_API_TOKEN", "token"),
			want: []string{`billing_cloudflare_account_id (MY_BILLING_CLOUDFLARE_ACCOUNT_ID): not a Cloudflare account ID (32 lowercase hexadecimal digits, from the account's overview in the dashboard)`},
		},
		{
			name: "Google Cloud billing import of a budget without its subscription",
			env:  with(minimal(), "MY_BILLING_SOURCES", "gcp", "MY_BILLING_GCP_METHOD", "budget"),
			want: []string{`billing_gcp_budget_subscription (MY_BILLING_GCP_BUDGET_SUBSCRIPTION): required when billing_sources includes gcp and billing_gcp_method is budget`},
		},
		{
			name: "malformed Google Cloud billing settings",
			env: with(minimal(), "MY_BILLING_GCP_METHOD", "pubsub", "MY_BILLING_GCP_TABLE", "billing_export.table",
				"MY_BILLING_GCP_QUERY_PROJECT", "My_Project", "MY_BILLING_GCP_PROJECTS", "my-social,my-social",
				"MY_BILLING_GCP_LABEL", "app", "MY_BILLING_GCP_MAX_BYTES_BILLED", "0", "MY_BILLING_GCP_BUDGET_SUBSCRIPTION", "my-billing-budget"),
			want: []string{
				`billing_gcp_method (MY_BILLING_GCP_METHOD): unknown value "pubsub"; want one of bigquery, budget`,
				`billing_gcp_table (MY_BILLING_GCP_TABLE): "billing_export.table" is not project.dataset.table, such as my-project.billing_export.gcp_billing_export_v1_012345_6789AB_CDEF01`,
				`billing_gcp_query_project (MY_BILLING_GCP_QUERY_PROJECT): "My_Project" is not a Google Cloud project ID, such as my-project`,
				`billing_gcp_projects (MY_BILLING_GCP_PROJECTS): "my-social" is listed twice`,
				`billing_gcp_label (MY_BILLING_GCP_LABEL): "app" is not key=value, such as app=my`,
				`billing_gcp_max_bytes_billed (MY_BILLING_GCP_MAX_BYTES_BILLED): must be a whole number from 1 to 9223372036854775807`,
				`billing_gcp_budget_subscription (MY_BILLING_GCP_BUDGET_SUBSCRIPTION): "my-billing-budget" is not the full name of a Pub/Sub subscription, such as projects/my-project/subscriptions/my-billing-budget`,
			},
		},
		{
			name: "AWS billing filter without its values",
			env:  with(minimal(), "MY_BILLING_AWS_FILTER", "tag"),
			want: []string{`billing_aws_tag (MY_BILLING_AWS_TAG): required when billing_aws_filter is tag`},
		},
		{
			name: "AWS billing linked accounts missing",
			env:  with(minimal(), "MY_BILLING_AWS_FILTER", "linked_account"),
			want: []string{`billing_aws_linked_accounts (MY_BILLING_AWS_LINKED_ACCOUNTS): required when billing_aws_filter is linked_account`},
		},
		{
			name: "malformed AWS billing settings",
			env: with(minimal(), "MY_BILLING_AWS_METRIC", "BlendedCost", "MY_BILLING_AWS_LINKED_ACCOUNTS", "1234",
				"MY_BILLING_AWS_TAG", "app", "MY_BILLING_AWS_ROLE_ARN", "arn:aws:iam::123456789012:user/me"),
			want: []string{
				`billing_aws_metric (MY_BILLING_AWS_METRIC): unknown value "BlendedCost"; want one of NetUnblendedCost, UnblendedCost`,
				`billing_aws_tag (MY_BILLING_AWS_TAG): "app" is not key=value, such as app=my`,
				`billing_aws_linked_accounts (MY_BILLING_AWS_LINKED_ACCOUNTS): "1234" is not a 12-digit AWS account ID`,
				`billing_aws_role_arn (MY_BILLING_AWS_ROLE_ARN): "arn:aws:iam::123456789012:user/me" is not the ARN of an IAM role, such as arn:aws:iam::123456789012:role/my-billing`,
			},
		},
		{
			name: "malformed webhook destinations",
			env:  with(minimal(), "MY_WEBHOOK_ALLOWED_DESTINATIONS", "n8n.internal, http://n8n.internal:5678"),
			want: []string{`webhook_allowed_destinations (MY_WEBHOOK_ALLOWED_DESTINATIONS): entry #2 "http://n8n.internal:5678" must be a lower-case host name, an IP address, or a CIDR such as 10.0.0.0/8`},
		},
		{
			name: "malformed login provider destinations",
			env:  with(minimal(), "MY_LOGIN_PROVIDER_ALLOWED_DESTINATIONS", "https://keycloak.internal"),
			want: []string{`login_provider_allowed_destinations (MY_LOGIN_PROVIDER_ALLOWED_DESTINATIONS): entry #1 "https://keycloak.internal" must be a lower-case host name, an IP address, or a CIDR such as 10.0.0.0/8`},
		},
		{
			name: "trusted proxy with a zone",
			env:  with(minimal(), "MY_TRUSTED_PROXIES", "fe80::1%eth0"),
			want: []string{`trusted_proxies (MY_TRUSTED_PROXIES): entry #1 "fe80::1%eth0" must be a CIDR such as 10.0.0.0/8 or an IP address`},
		},
		{
			name: "smtp without a sender or a host",
			env:  with(minimal(), "MY_MAIL", "smtp"),
			want: []string{
				"mail_from (MY_MAIL_FROM): required when mail is not none",
				"mail_smtp_host (MY_MAIL_SMTP_HOST): required when mail is smtp",
			},
		},
		{
			name: "malformed mail settings",
			env:  with(minimal(), "MY_MAIL", "smtp", "MY_MAIL_FROM", "My <noreply@example.org>", "MY_MAIL_SMTP_HOST", "smtp.example.org:587", "MY_MAIL_SMTP_PORT", "0"),
			want: []string{
				"mail_from (MY_MAIL_FROM): must be a bare email address such as noreply@example.com",
				"mail_smtp_host (MY_MAIL_SMTP_HOST): must be a host name or an IP address, without scheme or port",
				`mail_smtp_port (MY_MAIL_SMTP_PORT): port "0" must be a number from 1 to 65535`,
			},
		},
		{
			name: "captcha without keys",
			env:  with(minimal(), "MY_CAPTCHA", "recaptcha"),
			want: []string{
				"captcha_site_key (MY_CAPTCHA_SITE_KEY): required when captcha is not none",
				"captcha_secret_key (MY_CAPTCHA_SECRET_KEY): required when captcha is not none",
			},
		},
		{
			name: "stripe without keys",
			env:  with(minimal(), "MY_PAYMENTS", "stripe"),
			want: []string{
				"payments_stripe_secret_key (MY_PAYMENTS_STRIPE_SECRET_KEY): required when payments is stripe",
				"payments_stripe_webhook_secret (MY_PAYMENTS_STRIPE_WEBHOOK_SECRET): required when payments is stripe",
			},
		},
		{
			name: "stripe with a publishable key and a bare secret",
			env: with(with(with(minimal(), "MY_PAYMENTS", "stripe"),
				"MY_PAYMENTS_STRIPE_SECRET_KEY", "pk_live_abc"), "MY_PAYMENTS_STRIPE_WEBHOOK_SECRET", "whsec_"),
			want: []string{
				"payments_stripe_secret_key (MY_PAYMENTS_STRIPE_SECRET_KEY): must be a Stripe secret key",
				"payments_stripe_webhook_secret (MY_PAYMENTS_STRIPE_WEBHOOK_SECRET): must be a Stripe webhook signing secret",
			},
		},
		{
			name: "payjp without keys",
			env:  with(minimal(), "MY_PAYMENTS", "payjp"),
			want: []string{
				"payments_payjp_secret_key (MY_PAYMENTS_PAYJP_SECRET_KEY): required when payments is payjp",
				"payments_payjp_public_key (MY_PAYMENTS_PAYJP_PUBLIC_KEY): required when payments is payjp",
				"payments_payjp_webhook_token (MY_PAYMENTS_PAYJP_WEBHOOK_TOKEN): required when payments is payjp",
			},
		},
		{
			name: "payjp with swapped keys and a bare token",
			env: with(with(with(with(minimal(), "MY_PAYMENTS", "payjp"),
				"MY_PAYMENTS_PAYJP_SECRET_KEY", "pk_test_abc"), "MY_PAYMENTS_PAYJP_PUBLIC_KEY", "sk_test_abc"), "MY_PAYMENTS_PAYJP_WEBHOOK_TOKEN", "whook_"),
			want: []string{
				"payments_payjp_secret_key (MY_PAYMENTS_PAYJP_SECRET_KEY): must be a PAY.JP secret key",
				"payments_payjp_public_key (MY_PAYMENTS_PAYJP_PUBLIC_KEY): must be a PAY.JP public key",
				"payments_payjp_webhook_token (MY_PAYMENTS_PAYJP_WEBHOOK_TOKEN): must be a PAY.JP webhook token",
			},
		},
		{
			name: "payjp keys of two modes",
			env: with(with(with(with(minimal(), "MY_PAYMENTS", "payjp"),
				"MY_PAYMENTS_PAYJP_SECRET_KEY", "sk_live_abc"), "MY_PAYMENTS_PAYJP_PUBLIC_KEY", "pk_test_abc"), "MY_PAYMENTS_PAYJP_WEBHOOK_TOKEN", "whook_abc"),
			want: []string{"payments_payjp_public_key (MY_PAYMENTS_PAYJP_PUBLIC_KEY): must be of the mode of payments_payjp_secret_key"},
		},
		{
			name: "vapid private key that is not a P-256 key",
			env:  with(minimal(), "MY_VAPID_PRIVATE_KEY", "c2hvcnQ"),
			want: []string{"vapid_private_key (MY_VAPID_PRIVATE_KEY): "},
		},
		{
			name:  "captcha secret key in the config file",
			env:   with(minimal(), "MY_CONFIG", "my.toml"),
			files: map[string]string{"my.toml": "captcha = \"hcaptcha\"\ncaptcha_site_key = \"site\"\ncaptcha_secret_key = \"0x5eCrE7\"\n"},
			want: []string{
				"captcha_secret_key (MY_CAPTCHA_SECRET_KEY): is a secret; set MY_CAPTCHA_SECRET_KEY or MY_CAPTCHA_SECRET_KEY_FILE instead of the config file",
			},
		},
		{
			name: "unknown captcha service",
			env:  with(minimal(), "MY_CAPTCHA", "recaptcha-v3"),
			want: []string{`captcha (MY_CAPTCHA): unknown value "recaptcha-v3"`},
		},
		{
			name: "worker job types with a bad form",
			env:  with(minimal(), "MY_WORKER_JOB_TYPES", "federation.deliver, Federation*"),
			want: []string{`worker_job_types (MY_WORKER_JOB_TYPES): "Federation*" must be a job type such as federation.deliver or a prefix such as federation.*`},
		},
		{
			name: "worker job types together",
			env:  with(minimal(), "MY_WORKER_JOB_TYPES", "federation.*", "MY_WORKER_JOB_TYPES_EXCEPT", "media.process"),
			want: []string{"worker_job_types_except (MY_WORKER_JOB_TYPES_EXCEPT): cannot be set together with worker_job_types"},
		},
		{
			name: "worker job types on the web role",
			env:  with(minimal(), "MY_WORKER_JOB_TYPES", "federation.*", "MY_ROLE", "web"),
			want: []string{"worker_job_types (MY_WORKER_JOB_TYPES): needs a process that runs jobs, role = all or worker, not web"},
		},
		{
			name: "excluded job types on the inline queue",
			env:  with(minimal(), "MY_WORKER_JOB_TYPES_EXCEPT", "federation.*", "MY_QUEUE", "inline"),
			want: []string{"worker_job_types_except (MY_WORKER_JOB_TYPES_EXCEPT): works only with queue = db, not inline"},
		},
		{
			name: "worker job concurrency out of range",
			env:  with(minimal(), "MY_WORKER_JOB_CONCURRENCY", "129"),
			want: []string{"worker_job_concurrency (MY_WORKER_JOB_CONCURRENCY): must be a whole number from 1 to 128"},
		},
		{
			name: "database acquire timeout that is not a duration",
			env:  with(minimal(), "MY_DATABASE", "postgres", "MY_DATABASE_ACQUIRE_TIMEOUT", "soon"),
			want: []string{"database_acquire_timeout (MY_DATABASE_ACQUIRE_TIMEOUT): must be a Go duration of 0 or more, for example 60s; 0 waits without a limit"},
		},
		{
			name: "negative database acquire timeout",
			env:  with(minimal(), "MY_DATABASE", "postgres", "MY_DATABASE_ACQUIRE_TIMEOUT", "-1s"),
			want: []string{"database_acquire_timeout (MY_DATABASE_ACQUIRE_TIMEOUT): must be a Go duration of 0 or more, for example 60s; 0 waits without a limit"},
		},
		{
			name: "database acquire timeout on SQLite",
			env:  with(minimal(), "MY_DATABASE_ACQUIRE_TIMEOUT", "5s"),
			want: []string{"database_acquire_timeout (MY_DATABASE_ACQUIRE_TIMEOUT): works only with database = postgres, not sqlite, which has no limit on connections to wait for"},
		},
		{
			name: "worker job concurrency of zero",
			env:  with(minimal(), "MY_WORKER_JOB_CONCURRENCY", "0"),
			want: []string{"worker_job_concurrency (MY_WORKER_JOB_CONCURRENCY): must be a whole number from 1 to 128"},
		},
		{
			name: "worker job concurrency on the web role",
			env:  with(minimal(), "MY_WORKER_JOB_CONCURRENCY", "2", "MY_ROLE", "web"),
			want: []string{"worker_job_concurrency (MY_WORKER_JOB_CONCURRENCY): above 1 needs a process that runs jobs, role = all or worker, not web"},
		},
		{
			name: "worker job concurrency on the inline queue",
			env:  with(minimal(), "MY_WORKER_JOB_CONCURRENCY", "2", "MY_QUEUE", "inline"),
			want: []string{"worker_job_concurrency (MY_WORKER_JOB_CONCURRENCY): above 1 works only with queue = db, not inline"},
		},
		{
			name: "Cloud Tasks routes without queue = cloudtasks",
			env:  with(minimal(), "MY_QUEUE_CLOUDTASKS_ROUTES", "federation.*=projects/p/locations/l/queues/q"),
			want: []string{"queue_cloudtasks_routes (MY_QUEUE_CLOUDTASKS_ROUTES): needs queue = cloudtasks, not db"},
		},
		{
			name: "a route with a bad type",
			env:  with(minimal(), "MY_QUEUE_CLOUDTASKS_ROUTES", "Federation*=projects/p/locations/l/queues/q"),
			want: []string{`queue_cloudtasks_routes (MY_QUEUE_CLOUDTASKS_ROUTES): "Federation*" must be a job type such as federation.deliver or a prefix such as federation.*, then = and a queue`},
		},
		{
			name: "a route without a queue",
			env:  with(minimal(), "MY_QUEUE_CLOUDTASKS_ROUTES", "federation.*"),
			want: []string{`queue_cloudtasks_routes (MY_QUEUE_CLOUDTASKS_ROUTES): "federation.*" has no queue`},
		},
		{
			name: "two routes of one type",
			env:  with(minimal(), "MY_QUEUE_CLOUDTASKS_ROUTES", "federation.*=projects/p/locations/l/queues/a,federation.*=projects/p/locations/l/queues/b"),
			want: []string{`queue_cloudtasks_routes (MY_QUEUE_CLOUDTASKS_ROUTES): "federation.*" has two routes`},
		},
		{
			name: "a Cloud Tasks route with a bad receiver",
			env:  with(minimal(), "MY_QUEUE_CLOUDTASKS_ROUTES", "federation.*=projects/p/locations/l/queues/q@http://worker.example.com"),
			want: []string{`queue_cloudtasks_routes (MY_QUEUE_CLOUDTASKS_ROUTES): the receiver of "federation.*": must be an absolute https URL without a path, such as https://my-worker-abc123-an.a.run.app`},
		},
		{
			name: "inline queue with a split role",
			env:  with(minimal(), "MY_QUEUE", "inline", "MY_ROLE", "worker"),
			want: []string{"queue (MY_QUEUE): inline runs jobs in the enqueuing process and requires role = all, not worker"},
		},
		{
			name: "metrics on the public listener",
			env:  with(minimal(), "MY_METRICS_EXPORTER", "prometheus", "MY_METRICS_LISTEN", ":8080"),
			want: []string{"metrics_listen (MY_METRICS_LISTEN): must differ from listen: the metrics are never served on the public listener"},
		},
		{
			name: "bad emf dimensions",
			env:  with(minimal(), "MY_METRICS_EMF_DIMENSIONS", "my.surface, Account"),
			want: []string{"metrics_emf_dimensions (MY_METRICS_EMF_DIMENSIONS): must be comma-separated label keys of lower-case letters, digits, dots, and underscores, such as my.surface"},
		},
		{
			name: "trace sample ratio above 1",
			env:  with(minimal(), "MY_TRACES_SAMPLE_RATIO", "1.5"),
			want: []string{"traces_sample_ratio (MY_TRACES_SAMPLE_RATIO): must be a number from 0 to 1, for example 0.01"},
		},
		{
			name: "trace sample ratio not a number",
			env:  with(minimal(), "MY_TRACES_SAMPLE_RATIO", "NaN"),
			want: []string{"traces_sample_ratio (MY_TRACES_SAMPLE_RATIO): must be a number from 0 to 1, for example 0.01"},
		},
		{
			name: "private networks in the production profile",
			env:  with(minimal(), "MY_HTTP_ALLOW_PRIVATE_NETWORKS", "true"),
			want: []string{"http_allow_private_networks (MY_HTTP_ALLOW_PRIVATE_NETWORKS): true is refused in the production profile; set profile = development"},
		},
		{
			name: "push destinations in the production profile",
			env:  with(minimal(), "MY_PUSH_ALLOWED_DESTINATIONS", "localhost"),
			want: []string{"push_allowed_destinations (MY_PUSH_ALLOWED_DESTINATIONS): is refused in the production profile; set profile = development"},
		},
		{
			name: "push destinations in the explicit production profile",
			env:  with(minimal(), "MY_PROFILE", "production", "MY_PUSH_ALLOWED_DESTINATIONS", "127.0.0.0/8"),
			want: []string{"push_allowed_destinations (MY_PUSH_ALLOWED_DESTINATIONS): is refused in the production profile; set profile = development"},
		},
		{
			name: "push destinations malformed",
			env:  with(minimal(), "MY_PROFILE", "development", "MY_PUSH_ALLOWED_DESTINATIONS", "https://localhost"),
			want: []string{`push_allowed_destinations (MY_PUSH_ALLOWED_DESTINATIONS): entry #1 "https://localhost" must be a lower-case host name, an IP address, or a CIDR such as 10.0.0.0/8`},
		},
		{
			name: "secret sources",
			env:  with(minimal(), "MY_DATABASE_URL_FILE", "/x", "MY_KEK", unset, "MY_KEK_FILE", "/missing"),
			want: []string{
				"database_url (MY_DATABASE_URL): set only one of MY_DATABASE_URL and MY_DATABASE_URL_FILE",
				"kek (MY_KEK): MY_KEK_FILE: open /missing: file does not exist",
			},
		},
		{
			name: "file problems",
			env:  minimal(),
			file: "my.toml",
			files: map[string]string{"my.toml": `
hots = "typo.example"
role = 1.5
kek = "nope"
`},
			want: []string{
				`config file my.toml: unknown key "hots"`,
				"role (MY_ROLE): must be a string, a whole number, or a boolean in the config file, got float64",
				"kek (MY_KEK): is a secret; set MY_KEK or MY_KEK_FILE instead of the config file",
			},
		},
		{
			name: "file not found",
			env:  with(minimal(), "MY_CONFIG", "nope.toml"),
			want: []string{"config file: open nope.toml: file does not exist"},
		},
		{
			name:  "file syntax error",
			env:   minimal(),
			file:  "bad.toml",
			files: map[string]string{"bad.toml": "role = "},
			want:  []string{"config file bad.toml: toml: "},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skipExcluded(t, tt.env)
			src := source(tt.env, tt.files)
			src.File = tt.file
			cfg, _, err := Load(src)
			if cfg != nil {
				t.Errorf("Load() config = %+v, want nil", cfg)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("Load() error = %v, want *ValidationError", err)
			}
			got := make([]string, len(ve.Issues))
			for i, is := range ve.Issues {
				got[i] = is.String()
			}
			if len(got) != len(tt.want) {
				t.Fatalf("issues =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
			for i := range got {
				if !strings.HasPrefix(got[i], tt.want[i]) {
					t.Errorf("issue %d = %q, want prefix %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// skipExcluded skips a case whose environment selects an adapter that a build tag left out:
// Load would report that before the issue the case checks.
func skipExcluded(t *testing.T, env map[string]string) {
	t.Helper()
	for k, v := range env {
		if tag, ok := excludedValues[strings.ToLower(strings.TrimPrefix(k, "MY_"))][v]; ok {
			t.Skipf("the build tag %s leaves out %s = %s", tag, k, v)
		}
	}
}

// withPluginTokens is with, plus an address and a token for every kind; only with, in a build that refuses a destination.
func withPluginTokens(base map[string]string, kv ...string) map[string]string {
	if pluginsLeftOutTag != "" {
		return with(base, kv...)
	}
	for _, k := range kind.Delegated() {
		address, token := schemaField(k.Key(kind.SuffixAddress)).env(), schemaField(k.Key(kind.SuffixToken)).env()
		kv = append(kv, address, "unix:///run/my/plugin.sock", token, "s3cret")
	}
	kv = append(kv, "MY_PLUGIN_TRANSLATOR_NAME", "A translator")
	return with(base, kv...)
}

func schemaField(key string) *field {
	return &schema[slices.IndexFunc(schema, func(f field) bool { return f.key == key })]
}

func TestLoadSettingsRedactSecrets(t *testing.T) {
	_, settings, err := Load(source(withPluginTokens(minimal(), "MY_KEK_PREVIOUS", testKEK1, "MY_MAIL_SMTP_PASSWORD", "hunter3",
		"MY_CAPTCHA", "turnstile", "MY_CAPTCHA_SITE_KEY", "site", "MY_CAPTCHA_SECRET_KEY", "0x5eCrE7",
		"MY_VAPID_PRIVATE_KEY", "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw",
		"MY_KV", "valkey", "MY_VALKEY_URL", "valkey://user:pass@cache:6379/0",
		"MY_STREAM_POSTGRES_URL", "postgres://user:pass@db/my", "MY_STREAM_NATS_URL", "nats://user:pass@nats:4222", "MY_DATABASE_DEV_URL", "postgres://user:pass@db/my_dev",
		"MY_PAYMENTS", "stripe", "MY_PAYMENTS_STRIPE_SECRET_KEY", "rk_test_abc", "MY_PAYMENTS_STRIPE_WEBHOOK_SECRET", "whsec_abc",
		"MY_PAYMENTS_PAYJP_SECRET_KEY", "sk_test_abc", "MY_PAYMENTS_PAYJP_WEBHOOK_TOKEN", "whook_abc",
		"MY_TRANSLATOR_DEEPL_API_KEY", "deepl:fx", "MY_BILLING_CLOUDFLARE_API_TOKEN", "cf-token",
		"MY_VOICE_TURN_COTURN_SECRET", "turn", "MY_VOICE_TURN_CLOUDFLARE_API_TOKEN", "token",
		"MY_SEARCH_ELASTICSEARCH_API_KEY", "es-key", "MY_SEARCH_ELASTICSEARCH_PASSWORD", "es-password", "MY_SEARCH_OPENSEARCH_PASSWORD", "osp", "MY_SEARCH_MEILISEARCH_API_KEY", "meili",
		"MY_ERRORS_SENTRY_DSN", "https://key@o0.ingest.sentry.io/1",
		"MY_BLOB_S3_ACCESS_KEY_ID", "AKIAEXAMPLE", "MY_BLOB_S3_SECRET_ACCESS_KEY", "s3cr3t",
		"MY_TRANSLATOR_LIBRETRANSLATE_URL", "http://libretranslate:5000", "MY_TRANSLATOR_LIBRETRANSLATE_API_KEY", "lt-key",
		"MY_ORIGIN_SECRET", "0123456789abcdef0123456789abcdef", "MY_ORIGIN_SECRET_PREVIOUS", "fedcba9876543210fedcba9876543210", "MY_ORIGIN_SECRET_HEADER", "X-Via-Cdn"), nil))
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(settings))
	for i, s := range settings {
		keys[i] = s.Key
		if pluginsLeftOutTag != "" && strings.HasPrefix(s.Key, "plugin_") {
			continue // The build refuses a destination, so these have no value to redact.
		}
		if s.Secret && s.Value != "(redacted)" {
			t.Errorf("%s = %q, want redacted", s.Key, s.Value)
		}
	}
	for i := range schema {
		if !slices.Contains(keys, schema[i].key) {
			t.Errorf("settings miss %s", schema[i].key)
		}
	}
}

// The issue of an invalid stream_nats_url does not quote it: the URL may carry a password.
func TestLoadStreamNATSURLIssueHidesTheURL(t *testing.T) {
	const password = "s3cret-pw"
	for _, url := range []string{
		"http://user:" + password + "@nats:4222",
		"nats://user:" + password + "@nats:4222/my",
		"nats://user:" + password + "@nats:4222?name=my",
		"nats://user:" + password + "@",
	} {
		env := with(minimal(), "MY_STREAM", "nats", "MY_STREAM_NATS_URL", url)
		t.Run(url, func(t *testing.T) {
			skipExcluded(t, env)
			_, _, err := Load(source(env, nil))
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("Load() error = %v, want *ValidationError", err)
			}
			for _, is := range ve.Issues {
				if strings.Contains(is.String(), password) {
					t.Errorf("issue %q quotes the URL", is)
				}
			}
		})
	}
}

func TestSchemaWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for i := range schema {
		f := &schema[i]
		if seen[f.key] {
			t.Errorf("duplicate key %s", f.key)
		}
		seen[f.key] = true
		if f.doc == "" || f.set == nil {
			t.Errorf("%s: doc and set are required", f.key)
		}
		if f.def != "" {
			if err := validate(f, f.def); err != nil {
				t.Errorf("%s: default %q is invalid: %v", f.key, f.def, err)
			}
		}
		if f.secret && f.def != "" {
			t.Errorf("%s: secrets have no default", f.key)
		}
	}
}

// TestServerOrigin checks that the server is reached over plain HTTP only when web_origin says so
// on host, and over HTTPS in every other setup.
func TestServerOrigin(t *testing.T) {
	for _, c := range []struct{ host, webOrigin, want string }{
		{"social.example.org", unset, "https://social.example.org"},
		{"social.example.org", "https://social.example.org", "https://social.example.org"},
		{"localhost:8080", "http://localhost:8080", "http://localhost:8080"},
		// A web client served elsewhere (a development server) says nothing about the server's scheme.
		{"localhost:8080", "http://localhost:5173", "https://localhost:8080"},
		{"social.example.org", "http://localhost:5173", "https://social.example.org"},
	} {
		cfg, _, err := Load(source(with(minimal(), "MY_HOST", c.host, "MY_WEB_ORIGIN", c.webOrigin), nil))
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.ServerOrigin(); got != c.want {
			t.Errorf("host %q, web origin %q: ServerOrigin() = %q, want %q", c.host, c.webOrigin, got, c.want)
		}
	}
}

// TestStatusPageURL checks that status_page_url is empty by default and takes only an absolute https URL
// (ADR-0088 §20).
func TestStatusPageURL(t *testing.T) {
	cfg, _, err := Load(source(minimal(), nil))
	if err != nil || cfg.StatusPageURL != "" {
		t.Fatalf("default: StatusPageURL = %q, err = %v", cfg.StatusPageURL, err)
	}
	for _, v := range []string{"https://status.example.org", "https://example.org/status?page=1"} {
		cfg, _, err := Load(source(with(minimal(), "MY_STATUS_PAGE_URL", v), nil))
		if err != nil {
			t.Errorf("%q: %v", v, err)
			continue
		}
		if cfg.StatusPageURL != v {
			t.Errorf("%q: StatusPageURL = %q", v, cfg.StatusPageURL)
		}
	}
	for _, v := range []string{
		"http://status.example.org",
		"https:///no-host",
		"https://user@status.example.org",
		"https://status.example.org#now",
		"mailto:status@example.org",
		"/status",
		"status.example.org",
	} {
		if _, _, err := Load(source(with(minimal(), "MY_STATUS_PAGE_URL", v), nil)); err == nil || !strings.Contains(err.Error(), "status_page_url (MY_STATUS_PAGE_URL)") {
			t.Errorf("%q: err = %v, want a status_page_url error", v, err)
		}
	}
}

// TestSourceURL checks that source_url takes an https URL or a mailto: address (AGPL-3.0 section 13) and that the
// server refuses to start with anything else.
func TestSourceURL(t *testing.T) {
	for _, v := range []string{
		"https://github.com/mycroblog/my",
		"https://git.example.org/fork/my/-/tree/v1.2.3",
		"mailto:source@example.org",
		"mailto:source@example.org?subject=Source%20code",
	} {
		cfg, _, err := Load(source(with(minimal(), "MY_SOURCE_URL", v), nil))
		if err != nil {
			t.Errorf("%q: %v", v, err)
			continue
		}
		if cfg.SourceURL != v {
			t.Errorf("%q: SourceURL = %q", v, cfg.SourceURL)
		}
	}
	for _, v := range []string{
		"http://github.com/mycroblog/my",
		"https:///no-host",
		"https://user@git.example.org/my",
		"https://git.example.org/my#readme",
		"ftp://git.example.org/my",
		"ssh://example.org/mycroblog/my",
		"mailto:",
		"mailto:no-address",
		"mailto://source@example.org",
		"/relative/path",
	} {
		if _, _, err := Load(source(with(minimal(), "MY_SOURCE_URL", v), nil)); err == nil || !strings.Contains(err.Error(), "source_url (MY_SOURCE_URL)") {
			t.Errorf("%q: err = %v, want a source_url error", v, err)
		}
	}
}

func TestConfigLogValueRedactsSecrets(t *testing.T) {
	cfg, _, err := Load(source(with(minimal(), "MY_DATABASE_URL", "postgres://user:hunter2@db/my", "MY_KEK_PREVIOUS", testKEK1, "MY_MAIL_SMTP_PASSWORD", "hunter3",
		"MY_CAPTCHA", "hcaptcha", "MY_CAPTCHA_SITE_KEY", "site", "MY_CAPTCHA_SECRET_KEY", "0x5eCrE7",
		"MY_KV", "valkey", "MY_VALKEY_URL", "valkey://user:pass@cache:6379/0",
		"MY_STREAM_POSTGRES_URL", "postgres://user:pass@db/my",
		"MY_BILLING_CLOUDFLARE_ACCOUNT_ID", "023e105f4ecef8ad9ca31a8372d0c353", "MY_BILLING_CLOUDFLARE_API_TOKEN", "cf-billing-read-token"), nil))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("config", "config", cfg)
	out := buf.String()
	for _, secret := range []string{"hunter2", "hunter3", "0x5eCrE7", "cf-billing-read-token", string(cfg.KEK), string(cfg.PreviousKEKs[0]), testKEK, testKEK1} {
		if strings.Contains(out, secret) {
			t.Errorf("log output %q contains secret %q", out, secret)
		}
	}
	for _, want := range []string{"config.host=social.example.org", "config.database_url=(redacted)", "config.kek=(redacted)", "config.kek_previous=1", "config.captcha_secret_key=(redacted)", "config.billing_cloudflare_api_token=(redacted)"} {
		if !strings.Contains(out, want) {
			t.Errorf("log output %q does not contain %q", out, want)
		}
	}
}

// TestMediaOrigin checks that media_origin is empty by default, which serves the media from the
// server's own origin, and takes an https origin, or an http one on a loopback host.
func TestMediaOrigin(t *testing.T) {
	cfg, _, err := Load(source(minimal(), nil))
	if err != nil || cfg.MediaOrigin != "" || cfg.MediaBaseURL() != cfg.ServerOrigin() {
		t.Fatalf("default: MediaOrigin = %q, MediaBaseURL() = %q, err = %v", cfg.MediaOrigin, cfg.MediaBaseURL(), err)
	}
	for _, v := range []string{"https://media.example", "https://cdn.example.org:8443", "http://localhost:9000", "http://127.0.0.1:9000", "http://[::1]:9000"} {
		cfg, _, err := Load(source(with(minimal(), "MY_MEDIA_ORIGIN", v), nil))
		if err != nil {
			t.Errorf("%q: %v", v, err)
			continue
		}
		if cfg.MediaOrigin != v || cfg.MediaBaseURL() != v {
			t.Errorf("%q: MediaOrigin = %q, MediaBaseURL() = %q", v, cfg.MediaOrigin, cfg.MediaBaseURL())
		}
	}
	for _, v := range []string{
		"https://media.example/media",
		"https://media.example/",
		"https://media.example?x=1",
		"https://media.example#x",
		"http://media.example",
		"http://192.0.2.1:9000",
		"ftp://media.example",
		"media.example",
		"https://user@media.example",
		"https://Media.example",
		"/media",
	} {
		if _, _, err := Load(source(with(minimal(), "MY_MEDIA_ORIGIN", v), nil)); err == nil || !strings.Contains(err.Error(), "media_origin (MY_MEDIA_ORIGIN)") {
			t.Errorf("%q: err = %v, want a media_origin error", v, err)
		}
	}
}

func TestQueueRoutes(t *testing.T) {
	cfg := &Config{
		Queue: "cloudtasks", QueueCloudTasksURL: "https://default.example.com",
		QueueCloudTasksRoutes: []QueueRoute{
			{Pattern: "media.*", Queue: "projects/p/locations/l/queues/m", URL: "https://media.example.com"},
			{Pattern: "federation.*", Queue: "projects/p/locations/l/queues/f"},
		},
	}
	routes := cfg.QueueRoutes()
	if len(routes) != 2 || routes[0].URL != "https://media.example.com" || routes[1].URL != "https://default.example.com" {
		t.Fatalf("QueueRoutes = %+v, want the default receiver where a route names none", routes)
	}
	line, hash := cfg.QueueRoutesSummary()
	want := "federation.*=projects/p/locations/l/queues/f@https://default.example.com,media.*=projects/p/locations/l/queues/m@https://media.example.com"
	if line != want {
		t.Errorf("summary = %q, want %q", line, want)
	}

	// The order of the setting does not change the hash, which is what processes are compared by.
	other := &Config{
		Queue: "cloudtasks", QueueCloudTasksURL: "https://default.example.com",
		QueueCloudTasksRoutes: []QueueRoute{cfg.QueueCloudTasksRoutes[1], cfg.QueueCloudTasksRoutes[0]},
	}
	if _, h := other.QueueRoutesSummary(); h != hash {
		t.Errorf("hash = %s, want %s for the same routes in another order", h, hash)
	}
	other.QueueCloudTasksRoutes = other.QueueCloudTasksRoutes[:1]
	if _, h := other.QueueRoutesSummary(); h == hash {
		t.Error("different routes have the same hash")
	}

	// Routes of another queue are not used.
	if got := (&Config{Queue: "db", QueueCloudTasksRoutes: []QueueRoute{{Pattern: "a"}}}).QueueRoutes(); len(got) != 0 {
		t.Errorf("QueueRoutes with queue = db = %+v", got)
	}
}

func TestDatabaseAcquireTimeout(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want time.Duration
	}{
		{"nothing to wait for on SQLite", minimal(), 0},
		{"default on PostgreSQL", with(minimal(), "MY_DATABASE", "postgres"), 60 * time.Second},
		{"set", with(minimal(), "MY_DATABASE", "postgres", "MY_DATABASE_ACQUIRE_TIMEOUT", "5s"), 5 * time.Second},
		{"zero waits without a limit", with(minimal(), "MY_DATABASE", "postgres", "MY_DATABASE_ACQUIRE_TIMEOUT", "0s"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _, err := Load(source(tc.env, nil))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.DatabaseAcquireTimeout != tc.want {
				t.Errorf("DatabaseAcquireTimeout = %s, want %s", cfg.DatabaseAcquireTimeout, tc.want)
			}
		})
	}
}

// TestPaymentsAccountShared checks that payments_account_shared is off by default, takes a boolean
// from the environment and the file, refuses any other value, and is in the reference.
func TestPaymentsAccountShared(t *testing.T) {
	for _, tc := range []struct {
		name  string
		env   map[string]string
		files map[string]string
		want  bool
	}{
		{"off by default", minimal(), nil, false},
		{"on", with(minimal(), "MY_PAYMENTS_ACCOUNT_SHARED", "true"), nil, true},
		{"off", with(minimal(), "MY_PAYMENTS_ACCOUNT_SHARED", "false"), nil, false},
		{"on in the file", with(minimal(), "MY_CONFIG", "my.toml"), map[string]string{"my.toml": "payments_account_shared = true\n"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _, err := Load(source(tc.env, tc.files))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.PaymentsAccountShared != tc.want {
				t.Errorf("PaymentsAccountShared = %v, want %v", cfg.PaymentsAccountShared, tc.want)
			}
		})
	}
	for _, bad := range []string{"shared", "2"} {
		t.Run("refuses "+strconv.Quote(bad), func(t *testing.T) {
			cfg, _, err := Load(source(with(minimal(), "MY_PAYMENTS_ACCOUNT_SHARED", bad), nil))
			var ve *ValidationError
			if cfg != nil || !errors.As(err, &ve) || len(ve.Issues) != 1 || ve.Issues[0].Key != "payments_account_shared" {
				t.Errorf("Load(%q) = %+v, %v, want one issue of payments_account_shared", bad, cfg, err)
			}
		})
	}
	if !strings.Contains(Reference(), "payments_account_shared") {
		t.Error("the reference does not document payments_account_shared")
	}
}

// TestVersionedSourceURL checks that only the default source_url follows the version, and only for a release's tag.
func TestVersionedSourceURL(t *testing.T) {
	const fork = "https://git.example.org/fork/my"
	root, tree := DefaultSourceURL, DefaultSourceURL+"/tree/"
	for _, tt := range []struct{ source, version, want string }{
		{root, "v0.1.0", tree + "v0.1.0"},
		{root, "v0.1.0-rc.1", tree + "v0.1.0-rc.1"},
		{root, "v0.0.0-test.2", tree + "v0.0.0-test.2"},
		{root, "v1.20.3", tree + "v1.20.3"},
		{root, "dev", root},
		{root, "", root},
		{root, "0.1.0", root},
		{root, "v0.1", root},
		{root, "v0.1.0-3-gabcdef0", root},
		{root, "v0.1.0-dirty", root},
		{root, "v0.1.0-3-gabcdef0-dirty", root},
		{root, "abcdef0", root},
		{fork, "v0.1.0", fork},
		{"mailto:source@example.org", "v0.1.0", "mailto:source@example.org"},
	} {
		if got := VersionedSourceURL(tt.source, tt.version); got != tt.want {
			t.Errorf("VersionedSourceURL(%q, %q) = %q, want %q", tt.source, tt.version, got, tt.want)
		}
	}
}
