# Images, attachments and object storage

[简体中文](../uploads.md) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

Set `B` to the site URL and `TOKEN` to a session or scoped [API token](api.md).

## Uploads

Send raw image bytes. Use the returned path in Markdown or as your avatar. Set an empty avatar URL to restore the default.

```sh
# Send the image bytes and use the returned path in Markdown.
curl -X POST "$B/api/v1/uploads" -H "Authorization: Bearer $TOKEN" --data-binary @board.png
# {"path":"/media/3f2a….png","markdown":"![](/media/3f2a….png)",…}

# Set the avatar. An empty string resets it.
curl -X PATCH "$B/api/v1/me" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"avatar_url":"/media/3f2a….png"}'
```

The editor accepts inserted, pasted or dropped PNG, JPEG, GIF and WebP images up to 5 MB each. The limit is 200 files per user in 24 hours. The server inspects the bytes, rejects SVG and deduplicates by content hash.

Attach documents (PDF, DOCX, XLSX, PPTX, ODT), archives (ZIP, GZ, TAR, XZ, 7Z), text, logs, configuration files or patches up to 20 MB via the paperclip, drag and drop or `?filename=`. Markdown uses a link. Attachments download under their original names.

```sh
curl -X POST "$B/api/v1/uploads?filename=dmesg.log" -H "Authorization: Bearer $TOKEN" --data-binary @dmesg.log
# {"path":"/media/9c1e….log","markdown":"[dmesg.log](/media/9c1e….log)",…}
```

## Previews

Uploaded JPEG, PNG and WebP files use `/media/<hash>.<ext>?w=1600`. GIFs and images already within 1,600 pixels on the longest side keep the original. Previews honor EXIF orientation and use JPEG quality 82 or PNG for transparency. The first request populates `upload_previews`. Generation is limited to one job per image and two globally. A sample 3000×2000 photo shrank from 2.6 MB to about 200 KB in 0.3 seconds.

The viewer displays the preview while fetching and decoding the current original, preserving zoom on replacement. Navigating away cancels unfinished requests. Memory retains originals during browsing and HTTPS Cache Storage retains the last 50. Open original and Download always use the original. Query size and type at `GET /api/v1/media/{hash}`.

## Object storage

Without a bucket the database holds files. Standard Compose supplies SeaweedFS. Configure [S3 variables](configuration.md) including `FANSBBS_S3_BUCKET` for AWS S3, MinIO, R2, OSS or SeaweedFS. New files use the bucket while `/media/...` URLs stay stable. Images stream directly. Attachment downloads redirect with HTTP 302 to signed URLs valid for up to one hour.

Move existing uploads using the same database and storage configuration. You can rerun the command after interruption.

```sh
fansbbs move-uploads
```

**Back up the bucket separately.** A database backup excludes objects stored there.

### Direct uploads

The editor automatically uploads attachments over 20 MB directly when storage is available. The default limit is 1 GB, configurable via `FANSBBS_DIRECT_UPLOAD_MB`. Allow cross-origin PUT from the site in the bucket. A zero `limits.direct_upload_bytes` in `GET /api/v1/site` indicates no object storage.

1. POST `filename` and `size` to `/api/v1/uploads/direct`.
2. PUT the file to the returned signed URL.
3. POST to `/api/v1/uploads/direct/{key}/complete`. The server verifies the size before allowing downloads.

## Image caching and CDNs

Public avatars, originals, previews and generated images use content hashes, ETags and `Cache-Control: public, max-age=31536000, immutable`. HEAD and conditional requests work. Replacements get new URLs. On misses the app streams from storage.

Link cards use `/media/links/<id>/image.jpg?v=<fetch-time>`, preserve the actual MIME type and cache for seven days. Older URLs still work. Built images cache for a year and other static images for one hour.

With Cloudflare proxying and no bypass rule, check repeated requests for `CF-Cache-Status` changing from `MISS` to `HIT` and inspect `Cache-Control`. Browsers may use memory or disk directly. Older cached redirects can take 30 minutes to expire. Clear the browser cache to retest.

Private sites require authentication and send `private, no-store`. Purge public CDN copies when restricting access. Already downloaded copies cannot be recalled. Upload third-party images locally to bring them under site caching.
