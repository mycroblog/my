# blob-aws-s3

The media store: a private S3 bucket that the server reads and serves under `/media/`. It follows
[the backend contract](../README.md#the-backend-contract).

**This module has never been applied.** The tests mock the provider, so they show that the configuration is consistent, not that AWS accepts it. The server's `s3` adapter is tested against other S3-compatible stores, and this module adds nothing it lacks.

## Source

Pin it to the release you deploy, like every module of the deployment:

```hcl
module "blob" {
  source = "git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/blob-aws-s3?ref=v0.1.0&depth=1"
  # ...
}
```

| Input | Meaning |
| --- | --- |
| `bucket_name` | Name of the bucket, unique across AWS |
| `existing_bucket` | Use `bucket_name`, which exists, and manage none of its settings. Default `false` |
| `prefix` | Start of every object name (`tenant-a/`), so that instances share the bucket; the role then reaches only the objects under it. Default empty |
| `versioning` | Keep deleted and overwritten objects as noncurrent versions, and delete them after `noncurrent_version_days`. Default `false` |
| `noncurrent_version_days` | Days a noncurrent version is kept, 35 by default: at least the age of your oldest database backup |

| Output | Value |
| --- | --- |
| `env` | `MY_BLOB`, `MY_BLOB_S3_BUCKET`, `MY_BLOB_S3_REGION` (an existing bucket's own), and `MY_BLOB_S3_PREFIX` with a prefix |
| `secret_env` | Empty: no access key, the role is used |
| `permissions` | Reading, writing, and deleting objects and stopping a multipart upload, under the prefix; listing the whole bucket, so that a missing object is a 404 |

## Removing or moving the bucket

The bucket this module creates has `prevent_destroy`: a plan that would delete it fails, whether through a new `bucket_name`, `existing_bucket`, or another kind of media. To keep the bucket and stop managing it, as when moving to `existing_bucket = true`, take it out of the state first with a `removed` block, or `tofu state rm`, of the bucket's resource. To delete it, copy what you keep, empty it, and take it out of the state the same way before deleting it in AWS.

Versioning protects against a mistake, not against losing the account: keep a copy of the bucket in another account too
([Backup and restore](../../../../../docs/operations/backup.md#media-in-a-bucket)).
